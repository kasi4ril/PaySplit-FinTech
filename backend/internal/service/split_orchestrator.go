package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

type SplitOrchestrator struct {
	ledgerRepo *postgres.LedgerSplitRepository
	kycRepo    *postgres.KycBankingRepository
	destRepo   *postgres.DestinationRepository
	destSvc    *DestinationService
	authRepo   *postgres.AuthRepository
	payments   ports.PaymentProvider
	mailer     ports.EmailSender
}

func NewSplitOrchestrator(
	ledgerRepo *postgres.LedgerSplitRepository,
	kycRepo *postgres.KycBankingRepository,
	destRepo *postgres.DestinationRepository,
	destSvc *DestinationService,
	authRepo *postgres.AuthRepository,
	payments ports.PaymentProvider,
	mailer ports.EmailSender,
) *SplitOrchestrator {
	return &SplitOrchestrator{
		ledgerRepo: ledgerRepo,
		kycRepo:    kycRepo,
		destRepo:   destRepo,
		destSvc:    destSvc,
		authRepo:   authRepo,
		payments:   payments,
		mailer:     mailer,
	}
}

// ProcessConfirmedSalaryPayIn credits the user's salary account and executes active split rules automatically.
func (o *SplitOrchestrator) ProcessConfirmedSalaryPayIn(
	ctx context.Context,
	userID string,
	providerEventID string,
	providerTxRef string,
	amountKobo int64,
	triggerType string,
	initiatedBy *string,
) (postgres.SplitExecutionRecord, error) {
	if amountKobo <= 0 {
		return postgres.SplitExecutionRecord{}, fmt.Errorf("%w: pay-in amount must be positive", ErrValidation)
	}

	kyc, err := o.kycRepo.GetKycByUserID(ctx, userID)
	if err != nil || kyc.Status != "APPROVED" {
		return postgres.SplitExecutionRecord{}, ErrKycRequired
	}

	va, err := o.kycRepo.GetVirtualAccountByUserID(ctx, userID)
	if err != nil || va.Status != "ACTIVE" {
		return postgres.SplitExecutionRecord{}, fmt.Errorf("%w: active salary virtual account required", ErrValidation)
	}

	// 1. Credit the user's SALARY_COLLECTION ledger account idempotently
	payinIdem := fmt.Sprintf("payin_%s", providerEventID)
	journalID, err := o.ledgerRepo.CreditSalaryPayIn(
		ctx, userID, va.LedgerAccountID, payinIdem, providerTxRef, amountKobo, triggerType,
	)
	if err != nil {
		return postgres.SplitExecutionRecord{}, err
	}

	// 2. Execute split rules atomically against this confirmed salary deposit
	execRec, err := o.ledgerRepo.ExecuteSplitAtomic(
		ctx, userID, va.LedgerAccountID, triggerType, &journalID, &amountKobo, initiatedBy,
	)
	if err != nil {
		return postgres.SplitExecutionRecord{}, err
	}

	// 3. Dispatch outbound beneficiary payouts idempotently
	o.dispatchPendingBeneficiaryItems(ctx, userID, va.LedgerAccountID, &execRec)
	o.sendSplitNotificationEmail(ctx, userID, execRec)

	return execRec, nil
}

// RunManualSplit executes active split rules against currently available unallocated salary funds (FR-18).
func (o *SplitOrchestrator) RunManualSplit(ctx context.Context, userID, ip string) (postgres.SplitExecutionRecord, error) {
	kyc, err := o.kycRepo.GetKycByUserID(ctx, userID)
	if err != nil || kyc.Status != "APPROVED" {
		return postgres.SplitExecutionRecord{}, ErrKycRequired
	}

	va, err := o.kycRepo.GetVirtualAccountByUserID(ctx, userID)
	if err != nil || va.Status != "ACTIVE" {
		return postgres.SplitExecutionRecord{}, fmt.Errorf("%w: active salary account not found", ErrValidation)
	}

	execRec, err := o.ledgerRepo.ExecuteSplitAtomic(
		ctx, userID, va.LedgerAccountID, "MANUAL_RUN_NOW", nil, nil, &userID,
	)
	if err != nil {
		return postgres.SplitExecutionRecord{}, err
	}

	o.dispatchPendingBeneficiaryItems(ctx, userID, va.LedgerAccountID, &execRec)
	_ = o.authRepo.WriteAuditLog(ctx, &userID, "CUSTOMER", "MANUAL_SPLIT_EXECUTED", "SPLIT_EXECUTION", execRec.ID, ip, map[string]any{
		"allocated_kobo": execRec.AllocatedKobo,
		"remaining_kobo": execRec.RemainingKobo,
		"status":         execRec.Status,
	})
	o.sendSplitNotificationEmail(ctx, userID, execRec)

	return execRec, nil
}

// MoveWalletToSalary moves eligible funds from a Wallet back to the user's Salary Collection Account (FR-11).
func (o *SplitOrchestrator) MoveWalletToSalary(ctx context.Context, userID, walletID, idempotencyKey string, amountKobo int64, ip string) (string, error) {
	kyc, err := o.kycRepo.GetKycByUserID(ctx, userID)
	if err != nil || kyc.Status != "APPROVED" {
		return "", ErrKycRequired
	}
	va, err := o.kycRepo.GetVirtualAccountByUserID(ctx, userID)
	if err != nil {
		return "", err
	}
	wallet, err := o.destRepo.GetWalletByID(ctx, userID, walletID)
	if err != nil {
		return "", err
	}

	journalID, err := o.ledgerRepo.MoveWalletToSalaryAccount(
		ctx, userID, wallet.LedgerAccountID, va.LedgerAccountID, idempotencyKey, amountKobo,
	)
	if err != nil {
		return "", err
	}

	_ = o.authRepo.WriteAuditLog(ctx, &userID, "CUSTOMER", "WALLET_TO_SALARY_MOVE", "WALLET", walletID, ip, map[string]any{
		"amount_kobo": amountKobo,
		"journal_id":  journalID,
	})
	return journalID, nil
}

func (o *SplitOrchestrator) dispatchPendingBeneficiaryItems(
	ctx context.Context, userID, salaryLedgerAcctID string, execRec *postgres.SplitExecutionRecord,
) {
	for i := range execRec.Items {
		item := &execRec.Items[i]
		if item.Status != "PENDING" {
			continue
		}

		var snap struct {
			RuleName        string `json:"rule_name"`
			DestinationType string `json:"destination_type"`
			DestinationID   string `json:"destination_id"`
		}
		_ = json.Unmarshal(item.DestinationSnapshot, &snap)
		if snap.DestinationType != "BENEFICIARY" {
			continue
		}

		ben, err := o.destRepo.GetBeneficiaryByID(ctx, userID, snap.DestinationID)
		if err != nil {
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, salaryLedgerAcctID, "FAILED", "", "beneficiary not found", item.ActualKobo)
			item.Status = "FAILED"
			continue
		}

		plainAcct, err := o.destSvc.DecryptAccountNumber(ben.AccountNumberEncrypted)
		if err != nil {
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, salaryLedgerAcctID, "FAILED", "", "decryption error", item.ActualKobo)
			item.Status = "FAILED"
			continue
		}

		narration := "PaySplit Salary Allocation"
		if ben.Narration != nil && *ben.Narration != "" {
			narration = *ben.Narration
		}

		res, err := o.payments.InitiateTransfer(ctx, ports.PayoutRequest{
			IdempotencyKey: item.IdempotencyKey,
			AmountKobo:     item.ActualKobo,
			Currency:       "NGN",
			BankCode:       ben.BankCode,
			AccountNumber:  plainAcct,
			AccountName:    ben.AccountName,
			Narration:      narration,
		})
		if err != nil {
			// Network timeout: mark RETRYING without reversing funds prematurely
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, salaryLedgerAcctID, "RETRYING", "", err.Error(), item.ActualKobo)
			item.Status = "RETRYING"
			continue
		}

		normStatus := string(res.Status)
		_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, salaryLedgerAcctID, normStatus, res.ProviderRef, res.FailReason, item.ActualKobo)
		item.Status = normStatus
		if res.ProviderRef != "" {
			ref := res.ProviderRef
			item.ProviderRef = &ref
		}
	}
}

func (o *SplitOrchestrator) sendSplitNotificationEmail(ctx context.Context, userID string, execRec postgres.SplitExecutionRecord) {
	if o.mailer == nil {
		return
	}
	user, err := o.authRepo.GetUserByID(ctx, userID)
	if err != nil {
		return
	}
	_ = o.mailer.Send(ctx, ports.EmailMessage{
		ToEmail: user.Email,
		ToName:  user.FirstName,
		Subject: fmt.Sprintf("PaySplit Execution %s", execRec.Status),
		HTML: fmt.Sprintf(
			"<p>Hi %s,</p><p>Your salary split (<strong>%s</strong>) has completed with status <strong>%s</strong>. Allocated: ₦%.2f | Remaining: ₦%.2f.</p>",
			user.FirstName, execRec.TriggerType, execRec.Status,
			float64(execRec.AllocatedKobo)/100.0, float64(execRec.RemainingKobo)/100.0,
		),
	})
}

var _ = errors.New