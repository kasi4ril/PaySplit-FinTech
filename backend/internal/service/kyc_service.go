package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

var (
	ErrKycRequired         = errors.New("completed identity verification is required for this action")
	ErrProfileIncomplete   = errors.New("country and phone number must be set before KYC")
	ErrKycAlreadyApproved  = errors.New("identity verification is already approved")
	ErrInvalidKycSignature = errors.New("webhook signature verification failed")
	elevenDigitRegex       = regexp.MustCompile(`^\d{11}$`)
)

type KycService struct {
	authRepo *postgres.AuthRepository
	kycRepo  *postgres.KycBankingRepository
	verifier ports.VerificationProvider
	payments ports.PaymentProvider
	mailer   ports.EmailSender
	encKey   []byte // 32-byte AES-256 key for the raw identity number
}

func NewKycService(
	authRepo *postgres.AuthRepository,
	kycRepo *postgres.KycBankingRepository,
	verifier ports.VerificationProvider,
	payments ports.PaymentProvider,
	mailer ports.EmailSender,
	encryptionSecret string,
) *KycService {
	return &KycService{
		authRepo: authRepo,
		kycRepo:  kycRepo,
		verifier: verifier,
		payments: payments,
		mailer:   mailer,
		encKey:   derivePIIKey(encryptionSecret),
	}
}

type SubmitKycInput struct {
	UserID       string
	IDType       string // "BVN" or "NIN"
	IDNumber     string
	SelfieBase64 string
	// LivenessSessionID is preferred over SelfieBase64 when the vendor has
	// already attested liveness for this user.
	LivenessSessionID string
}

func (s *KycService) SubmitNigeriaKyc(ctx context.Context, in SubmitKycInput, ip string) (postgres.KycRecord, *postgres.VirtualAccountRecord, error) {
	user, err := s.authRepo.GetUserByID(ctx, in.UserID)
	if err != nil {
		return postgres.KycRecord{}, nil, err
	}
	if user.EmailVerifiedAt == nil {
		return postgres.KycRecord{}, nil, ErrEmailNotVerified
	}
	if user.CountryCode == nil || user.PhoneE164 == nil {
		return postgres.KycRecord{}, nil, ErrProfileIncomplete
	}

	existing, err := s.kycRepo.GetKycByUserID(ctx, in.UserID)
	if err == nil && existing.Status == string(ports.KycApproved) {
		return postgres.KycRecord{}, nil, ErrKycAlreadyApproved
	}

	idType := strings.ToUpper(strings.TrimSpace(in.IDType))
	idNum := strings.TrimSpace(in.IDNumber)
	if idType != "BVN" && idType != "NIN" {
		return postgres.KycRecord{}, nil, fmt.Errorf("%w: id_type must be BVN or NIN", ErrValidation)
	}
	if !elevenDigitRegex.MatchString(idNum) {
		return postgres.KycRecord{}, nil, fmt.Errorf("%w: %s must be exactly 11 digits", ErrValidation, idType)
	}
	hasSelfie := strings.TrimSpace(in.SelfieBase64) != ""
	hasSession := strings.TrimSpace(in.LivenessSessionID) != ""
	if !hasSelfie && !hasSession {
		return postgres.KycRecord{}, nil, fmt.Errorf("%w: a selfie capture or a completed liveness session is required", ErrValidation)
	}

	res, err := s.verifier.StartKyc(ctx, ports.KycRequest{
		UserID:            user.ID,
		Region:            "NIGERIA",
		IDType:            idType,
		IDNumber:          idNum,
		FirstName:         user.FirstName,
		LastName:          user.LastName,
		SelfieBase64:      in.SelfieBase64,
		LivenessSessionID: strings.TrimSpace(in.LivenessSessionID),
	})
	if err != nil {
		return postgres.KycRecord{}, nil, fmt.Errorf("verification provider error: %w", err)
	}

	sum := sha256.Sum256([]byte(idNum))
	idHash := hex.EncodeToString(sum[:])
	idMasked := maskIdentifier(idNum)

	// Keep the raw identifier only in encrypted form so an async approval can
	// provision the reserved account without asking the user to re-enter it.
	idEncrypted, err := encryptPII(s.encKey, idNum)
	if err != nil {
		return postgres.KycRecord{}, nil, fmt.Errorf("encrypt identity number: %w", err)
	}

	livenessState := "PENDING"
	switch {
	case res.LivenessPassed:
		livenessState = "PASSED"
	case res.Status == ports.KycRejected:
		livenessState = "FAILED"
	}

	saved, err := s.kycRepo.SaveKycSubmission(
		ctx, user.ID, "NIGERIA", idType, idHash, idMasked, idEncrypted, res.Provider, res.ProviderRef, livenessState, string(res.Status), res.Reason,
	)
	if err != nil {
		return postgres.KycRecord{}, nil, err
	}

	_ = s.authRepo.WriteAuditLog(ctx, &user.ID, user.Role, "KYC_SUBMITTED", "KYC", saved.ID, ip, map[string]any{
		"id_type":  idType,
		"provider": res.Provider,
		"status":   saved.Status,
	})

	var vaPtr *postgres.VirtualAccountRecord
	switch saved.Status {
	case string(ports.KycApproved):
		va, err := s.provisionSalaryAccountForUser(ctx, user, idNum)
		if err != nil {
			// Verification succeeded but account provisioning failed. Keep the
			// approval and surface the failure rather than silently downgrading.
			_ = s.authRepo.WriteAuditLog(ctx, &user.ID, user.Role, "SALARY_ACCOUNT_PROVISION_FAILED", "KYC", saved.ID, ip, map[string]any{
				"error": err.Error(),
			})
		} else {
			vaPtr = &va
		}
		s.notifyKycOutcome(ctx, user, "Approved", "Your identity verification is approved and your dedicated PaySplit salary account is ready.")
	case string(ports.KycRejected):
		s.notifyKycOutcome(ctx, user, "Rejected", "Your identity verification could not be approved: "+res.Reason)
	case string(ports.KycPendingReview):
		s.notifyKycOutcome(ctx, user, "Under review", "We could not automatically confirm that a live person was present. Your verification is with our team for review.")
	}

	return saved, vaPtr, nil
}

// CreateLivenessSession opens a hosted liveness step for the user, when the
// configured vendor supports one.
func (s *KycService) CreateLivenessSession(ctx context.Context, userID, redirectURL string) (ports.LivenessSession, error) {
	lp, ok := s.verifier.(ports.LivenessProvider)
	if !ok {
		return ports.LivenessSession{}, fmt.Errorf("%w: this verification provider does not support hosted liveness", ErrValidation)
	}
	if _, err := s.authRepo.GetUserByID(ctx, userID); err != nil {
		return ports.LivenessSession{}, err
	}
	// Each hosted session needs its own unique reference; reusing the user id
	// collides with previous sessions and with the verification reference.
	livenessRef := fmt.Sprintf("%s-liveness-%d", userID, time.Now().UnixNano())
	return lp.CreateLivenessSession(ctx, livenessRef, redirectURL)
}

// GetLivenessSession polls the vendor for the outcome of a liveness step.
func (s *KycService) GetLivenessSession(ctx context.Context, sessionID string) (ports.LivenessSession, error) {
	lp, ok := s.verifier.(ports.LivenessProvider)
	if !ok {
		return ports.LivenessSession{}, fmt.Errorf("%w: this verification provider does not support hosted liveness", ErrValidation)
	}
	return lp.GetLivenessSession(ctx, sessionID)
}

// HandleVerificationWebhook reconciles an async provider result. The event is
// recorded first so retries are idempotent; then the KYC record is updated and,
// on approval, the salary account is provisioned.
func (s *KycService) HandleVerificationWebhook(ctx context.Context, signature string, rawBody []byte) error {
	if !s.verifier.VerifyWebhookSignature(signature, rawBody) {
		return ErrInvalidKycSignature
	}

	eventID, result, err := s.verifier.ParseWebhook(rawBody)
	if err != nil {
		return fmt.Errorf("parse webhook: %w", err)
	}
	if eventID == "" {
		eventID = fmt.Sprintf("%s-%d", result.ProviderRef, time.Now().UnixNano())
	}

	if err := s.kycRepo.RecordWebhookEvent(ctx, result.Provider, eventID, "verification.completed", rawBody); err != nil {
		if errors.Is(err, postgres.ErrDuplicateWebhook) {
			return nil // already applied
		}
		return err
	}

	livenessState := "PENDING"
	switch {
	case result.LivenessPassed:
		livenessState = "PASSED"
	case result.Status == ports.KycRejected:
		livenessState = "FAILED"
	}

	rec, err := s.kycRepo.UpdateKycStatusByProviderRef(ctx, result.ProviderRef, livenessState, string(result.Status), result.Reason)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil // no matching submission; nothing to reconcile
		}
		return err
	}

	if rec.Status == string(ports.KycApproved) {
		if user, err := s.authRepo.GetUserByID(ctx, rec.UserID); err == nil {
			idNumber := ""
			if rec.IDNumberEncrypted != nil {
				if dec, derr := decryptPII(s.encKey, *rec.IDNumberEncrypted); derr == nil {
					idNumber = dec
				}
			}
			if _, perr := s.provisionSalaryAccountForUser(ctx, user, idNumber); perr != nil {
				_ = s.authRepo.WriteAuditLog(ctx, &rec.UserID, user.Role, "SALARY_ACCOUNT_PROVISION_FAILED", "KYC", rec.ID, "", map[string]any{
					"error": perr.Error(),
				})
			} else {
				s.notifyKycOutcome(ctx, user, "Approved", "Your identity verification is approved and your dedicated PaySplit salary account is ready.")
			}
		}
	}

	_ = s.authRepo.WriteAuditLog(ctx, &rec.UserID, "CUSTOMER", "KYC_WEBHOOK_APPLIED", "KYC", rec.ID, "", map[string]any{
		"status": rec.Status,
	})
	return nil
}

func (s *KycService) provisionSalaryAccountForUser(ctx context.Context, user postgres.UserRecord, bvnOrNin string) (postgres.VirtualAccountRecord, error) {
	if existing, err := s.kycRepo.GetVirtualAccountByUserID(ctx, user.ID); err == nil {
		return existing, nil
	}

	phone := ""
	if user.PhoneE164 != nil {
		phone = *user.PhoneE164
	}

	details, err := s.payments.ProvisionVirtualAccount(ctx, ports.VirtualAccountRequest{
		UserID:    user.ID,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Email:     user.Email,
		Phone:     phone,
		BVN:       bvnOrNin,
	})
	if err != nil {
		return postgres.VirtualAccountRecord{}, err
	}

	return s.kycRepo.CreateSalaryVirtualAccount(
		ctx,
		user.ID,
		details.Provider,
		details.ProviderAccountRef,
		details.AccountNumber,
		details.AccountName,
		details.BankName,
		details.BankCode,
	)
}

func (s *KycService) notifyKycOutcome(ctx context.Context, user postgres.UserRecord, outcome, message string) {
	if s.mailer == nil {
		return
	}
	_ = s.mailer.Send(ctx, KycResultEmail(user.FirstName, user.Email, outcome, message))
}

func maskIdentifier(raw string) string {
	if len(raw) <= 6 {
		return "******"
	}
	return raw[:3] + strings.Repeat("*", len(raw)-6) + raw[len(raw)-3:]
}
