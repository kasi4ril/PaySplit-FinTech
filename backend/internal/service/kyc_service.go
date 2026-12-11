package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

var (
	ErrKycRequired          = errors.New("completed identity verification is required for this action")
	ErrProfileIncomplete    = errors.New("country and phone number must be set before KYC")
	ErrKycAlreadyApproved   = errors.New("identity verification is already approved")
	elevenDigitRegex        = regexp.MustCompile(`^\d{11}$`)
)

type KycService struct {
	authRepo *postgres.AuthRepository
	kycRepo  *postgres.KycBankingRepository
	verifier ports.VerificationProvider
	payments ports.PaymentProvider
	mailer   ports.EmailSender
}

func NewKycService(
	authRepo *postgres.AuthRepository,
	kycRepo *postgres.KycBankingRepository,
	verifier ports.VerificationProvider,
	payments ports.PaymentProvider,
	mailer ports.EmailSender,
) *KycService {
	return &KycService{
		authRepo: authRepo,
		kycRepo:  kycRepo,
		verifier: verifier,
		payments: payments,
		mailer:   mailer,
	}
}

type SubmitKycInput struct {
	UserID       string
	IDType       string // "BVN" or "NIN"
	IDNumber     string
	SelfieBase64 string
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
	if strings.TrimSpace(in.SelfieBase64) == "" {
		return postgres.KycRecord{}, nil, fmt.Errorf("%w: selfie liveness capture is required", ErrValidation)
	}

	res, err := s.verifier.StartKyc(ctx, ports.KycRequest{
		UserID:       user.ID,
		Region:       "NIGERIA",
		IDType:       idType,
		IDNumber:     idNum,
		FirstName:    user.FirstName,
		LastName:     user.LastName,
		SelfieBase64: in.SelfieBase64,
	})
	if err != nil {
		return postgres.KycRecord{}, nil, fmt.Errorf("verification provider error: %w", err)
	}

	sum := sha256.Sum256([]byte(idNum))
	idHash := hex.EncodeToString(sum[:])
	idMasked := maskIdentifier(idNum)

	livenessState := "PENDING"
	if res.LivenessPassed {
		livenessState = "PASSED"
	} else if res.Status == ports.KycRejected {
		livenessState = "FAILED"
	}

	saved, err := s.kycRepo.SaveKycSubmission(
		ctx, user.ID, "NIGERIA", idType, idHash, idMasked, res.Provider, res.ProviderRef, livenessState, string(res.Status), res.Reason,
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
	if saved.Status == string(ports.KycApproved) {
		va, err := s.provisionSalaryAccountForUser(ctx, user, idNum)
		if err == nil {
			vaPtr = &va
		}
		s.notifyKycOutcome(ctx, user, "Approved", "Your identity verification is approved and your dedicated PaySplit salary account is ready.")
	} else if saved.Status == string(ports.KycRejected) {
		s.notifyKycOutcome(ctx, user, "Rejected", "Your identity verification could not be approved: "+res.Reason)
	}

	return saved, vaPtr, nil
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
	_ = s.mailer.Send(ctx, ports.EmailMessage{
		ToEmail: user.Email,
		ToName:  user.FirstName,
		Subject: fmt.Sprintf("PaySplit Verification %s", outcome),
		HTML:    fmt.Sprintf("<p>Hi %s,</p><p>%s</p>", user.FirstName, message),
	})
}

func maskIdentifier(raw string) string {
	if len(raw) <= 6 {
		return "******"
	}
	return raw[:3] + strings.Repeat("*", len(raw)-6) + raw[len(raw)-3:]
}