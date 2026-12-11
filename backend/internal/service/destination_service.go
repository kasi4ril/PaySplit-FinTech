package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/domain"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

var (
	tenDigitAcctRegex = regexp.MustCompile(`^\d{10}$`)
	validWalletCats   = map[string]bool{
		"SAVINGS": true, "EMERGENCY": true, "RENT": true, "BILLS": true,
		"EDUCATION": true, "TRAVEL": true, "INVESTMENT": true, "OTHER": true,
	}
	validBeneficiaryCats = map[string]bool{
		"FAMILY": true, "PERSONAL": true, "RENT": true, "UTILITIES": true,
		"EDUCATION": true, "BILLS": true, "OTHER": true,
	}
)

type DestinationService struct {
	destRepo *postgres.DestinationRepository
	kycRepo  *postgres.KycBankingRepository
	authRepo *postgres.AuthRepository
	payments ports.PaymentProvider
	encKey   []byte // 32-byte AES-256 key
}

func NewDestinationService(
	destRepo *postgres.DestinationRepository,
	kycRepo *postgres.KycBankingRepository,
	authRepo *postgres.AuthRepository,
	payments ports.PaymentProvider,
	encryptionSecret string,
) *DestinationService {
	sum := sha256.Sum256([]byte(encryptionSecret))
	return &DestinationService{
		destRepo: destRepo,
		kycRepo:  kycRepo,
		authRepo: authRepo,
		payments: payments,
		encKey:   sum[:],
	}
}

type CreateWalletInput struct {
	UserID      string
	Name        string
	Category    string
	TargetKobo  *int64
	Description string
}

func (s *DestinationService) CreateWallet(ctx context.Context, in CreateWalletInput) (postgres.WalletRecord, error) {
	name := strings.TrimSpace(in.Name)
	cat := strings.ToUpper(strings.TrimSpace(in.Category))
	if name == "" {
		return postgres.WalletRecord{}, fmt.Errorf("%w: wallet name is required", ErrValidation)
	}
	if !validWalletCats[cat] {
		return postgres.WalletRecord{}, fmt.Errorf("%w: unsupported wallet category", ErrValidation)
	}
	if in.TargetKobo != nil && *in.TargetKobo <= 0 {
		return postgres.WalletRecord{}, fmt.Errorf("%w: target amount must be positive", ErrValidation)
	}
	return s.destRepo.CreateWallet(ctx, in.UserID, name, cat, in.TargetKobo, strings.TrimSpace(in.Description))
}

type CreateBeneficiaryInput struct {
	UserID        string
	Name          string
	Category      string
	BankCode      string
	BankName      string
	AccountNumber string
	Narration     string
}

func (s *DestinationService) CreateBeneficiary(ctx context.Context, in CreateBeneficiaryInput) (postgres.BeneficiaryRecord, error) {
	name := strings.TrimSpace(in.Name)
	cat := strings.ToUpper(strings.TrimSpace(in.Category))
	bankCode := strings.TrimSpace(in.BankCode)
	bankName := strings.TrimSpace(in.BankName)
	acct := strings.TrimSpace(in.AccountNumber)

	if name == "" || bankCode == "" || bankName == "" {
		return postgres.BeneficiaryRecord{}, fmt.Errorf("%w: name, bank_code, and bank_name are required", ErrValidation)
	}
	if !validBeneficiaryCats[cat] {
		return postgres.BeneficiaryRecord{}, fmt.Errorf("%w: unsupported beneficiary category", ErrValidation)
	}
	if !tenDigitAcctRegex.MatchString(acct) {
		return postgres.BeneficiaryRecord{}, fmt.Errorf("%w: account number must be 10 digits", ErrValidation)
	}

	// Verify account name via payment provider lookup (FR-12)
	lookup, err := s.payments.LookupBankAccount(ctx, bankCode, acct)
	if err != nil {
		return postgres.BeneficiaryRecord{}, fmt.Errorf("%w: unable to verify bank account details: %v", ErrValidation, err)
	}

	encrypted, err := s.encryptString(acct)
	if err != nil {
		return postgres.BeneficiaryRecord{}, err
	}
	masked := "******" + acct[6:]

	return s.destRepo.CreateBeneficiary(
		ctx, in.UserID, name, cat, bankCode, bankName, encrypted, masked, lookup.AccountName, strings.TrimSpace(in.Narration),
	)
}

type CreateSplitRuleInput struct {
	UserID          string
	Name            string
	DestinationType string // "WALLET" or "BENEFICIARY"
	DestinationID   string
	AllocationType  string // "FIXED" or "PERCENTAGE"
	AllocationValue int64
	Priority        int
	Activate        bool
}

func (s *DestinationService) CreateSplitRule(ctx context.Context, in CreateSplitRuleInput, ip string) (postgres.SplitRuleRecord, error) {
	name := strings.TrimSpace(in.Name)
	destType := strings.ToUpper(strings.TrimSpace(in.DestinationType))
	allocType := strings.ToUpper(strings.TrimSpace(in.AllocationType))

	if name == "" || in.DestinationID == "" {
		return postgres.SplitRuleRecord{}, fmt.Errorf("%w: rule name and destination_id are required", ErrValidation)
	}

	// Validate domain math invariants
	if err := domain.ValidateRule(domain.SplitRule{
		DestinationType: domain.DestinationType(destType),
		DestinationID:   in.DestinationID,
		AllocationType:  domain.AllocationType(allocType),
		AllocationValue: in.AllocationValue,
		Priority:        in.Priority,
	}); err != nil {
		return postgres.SplitRuleRecord{}, fmt.Errorf("%w: %v", ErrValidation, err)
	}

	// Verify destination ownership
	var walletID, beneficiaryID *string
	switch destType {
	case "WALLET":
		if _, err := s.destRepo.GetWalletByID(ctx, in.UserID, in.DestinationID); err != nil {
			return postgres.SplitRuleRecord{}, fmt.Errorf("%w: wallet not found", ErrValidation)
		}
		walletID = &in.DestinationID
	case "BENEFICIARY":
		if _, err := s.destRepo.GetBeneficiaryByID(ctx, in.UserID, in.DestinationID); err != nil {
			return postgres.SplitRuleRecord{}, fmt.Errorf("%w: beneficiary not found", ErrValidation)
		}
		beneficiaryID = &in.DestinationID
	default:
		return postgres.SplitRuleRecord{}, fmt.Errorf("%w: destination_type must be WALLET or BENEFICIARY", ErrValidation)
	}

	status := "DRAFT"
	if in.Activate {
		// FR-06: Users cannot activate financial split rules until KYC is APPROVED
		kyc, err := s.kycRepo.GetKycByUserID(ctx, in.UserID)
		if err != nil || kyc.Status != "APPROVED" {
			return postgres.SplitRuleRecord{}, ErrKycRequired
		}
		status = "ACTIVE"
	}

	rule, err := s.destRepo.CreateSplitRule(
		ctx, in.UserID, name, destType, walletID, beneficiaryID, allocType, in.AllocationValue, in.Priority, status,
	)
	if err != nil {
		return postgres.SplitRuleRecord{}, err
	}

	_ = s.authRepo.WriteAuditLog(ctx, &in.UserID, "CUSTOMER", "SPLIT_RULE_CREATED", "SPLIT_RULE", rule.ID, ip, map[string]any{
		"destination_type": destType,
		"allocation_type":  allocType,
		"allocation_value": in.AllocationValue,
		"priority":         in.Priority,
		"status":           status,
	})

	return rule, nil
}

func (s *DestinationService) SetRuleStatus(ctx context.Context, userID, ruleID, targetStatus, ip string) (postgres.SplitRuleRecord, error) {
	st := strings.ToUpper(strings.TrimSpace(targetStatus))
	if st != "ACTIVE" && st != "PAUSED" {
		return postgres.SplitRuleRecord{}, fmt.Errorf("%w: status must be ACTIVE or PAUSED", ErrValidation)
	}
	if st == "ACTIVE" {
		kyc, err := s.kycRepo.GetKycByUserID(ctx, userID)
		if err != nil || kyc.Status != "APPROVED" {
			return postgres.SplitRuleRecord{}, ErrKycRequired
		}
	}
	updated, err := s.destRepo.UpdateSplitRuleStatus(ctx, userID, ruleID, st)
	if err != nil {
		return postgres.SplitRuleRecord{}, err
	}
	_ = s.authRepo.WriteAuditLog(ctx, &userID, "CUSTOMER", "SPLIT_RULE_STATUS_UPDATED", "SPLIT_RULE", ruleID, ip, map[string]any{
		"status": st,
	})
	return updated, nil
}

func (s *DestinationService) DecryptAccountNumber(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *DestinationService) encryptString(plain string) (string, error) {
	block, err := aes.NewCipher(s.encKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}