package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

// ErrPayCycleAlreadyProcessed means the salary was credited, but this month's
// cycle was already split by another deposit. Funds stay in the salary account.
var ErrPayCycleAlreadyProcessed = errors.New("this pay cycle has already been split")

// maxPayoutReconcileAttempts bounds how many times an uncertain beneficiary
// transfer is re-driven before it is left for manual review. Funds are never
// auto-reversed while the provider's state is unknown.
const maxPayoutReconcileAttempts = 8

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

	// 2. Execute split rules atomically against this confirmed salary deposit.
	// The pay cycle is claimed first so a second deposit in the same month is
	// credited but never split twice.
	return o.runPayCycleSplit(ctx, userID, va.LedgerAccountID, journalID, amountKobo, triggerType, initiatedBy)
}

// runPayCycleSplit claims the monthly cycle, runs the split, records the
// outcome, dispatches beneficiary transfers and sends the receipt.
func (o *SplitOrchestrator) runPayCycleSplit(
	ctx context.Context,
	userID, salaryLedgerAcctID, salaryJournalID string,
	amountKobo int64,
	triggerType string,
	initiatedBy *string,
) (postgres.SplitExecutionRecord, error) {
	cycleID, claimed, err := o.ledgerRepo.ClaimPayCycle(ctx, userID, PayCycleStart(time.Now()))
	if err != nil {
		return postgres.SplitExecutionRecord{}, err
	}
	if !claimed {
		// Keep the deposit, but do not allocate it again in this cycle.
		_ = o.ledgerRepo.MarkPayInSplitState(ctx, salaryJournalID, "SKIPPED_DUPLICATE_CYCLE")
		return postgres.SplitExecutionRecord{}, ErrPayCycleAlreadyProcessed
	}

	execRec, err := o.ledgerRepo.ExecuteSplitAtomic(
		ctx, userID, salaryLedgerAcctID, triggerType, &salaryJournalID, &amountKobo, initiatedBy,
	)
	if err != nil {
		_ = o.ledgerRepo.FailPayCycle(ctx, cycleID, err.Error())
		return postgres.SplitExecutionRecord{}, err
	}

	_ = o.ledgerRepo.CompletePayCycle(ctx, cycleID, execRec.ID, salaryJournalID, execRec.Status)

	o.dispatchPendingBeneficiaryItems(ctx, userID, salaryLedgerAcctID, &execRec)
	o.sendSplitNotificationEmail(ctx, userID, execRec)

	return execRec, nil
}

// SweepUnsplitPayIns recovers confirmed salary deposits whose split never ran
// (for example the process died between the credit and the split, or a webhook
// was retried away). It never discovers duplicate cycles because those journals
// are marked SKIPPED_DUPLICATE_CYCLE.
func (o *SplitOrchestrator) SweepUnsplitPayIns(ctx context.Context, olderThan time.Time, limit int) (int, error) {
	items, err := o.ledgerRepo.ListUnsplitSalaryPayIns(ctx, olderThan, limit)
	if err != nil {
		return 0, err
	}

	processed := 0
	for _, item := range items {
		kyc, err := o.kycRepo.GetKycByUserID(ctx, item.UserID)
		if err != nil || kyc.Status != "APPROVED" {
			continue
		}
		va, err := o.kycRepo.GetVirtualAccountByUserID(ctx, item.UserID)
		if err != nil || va.Status != "ACTIVE" {
			continue
		}

		_, err = o.runPayCycleSplit(ctx, item.UserID, va.LedgerAccountID, item.JournalID, item.AmountKobo, "AUTO_PAYIN", nil)
		switch {
		case err == nil:
			processed++
		case errors.Is(err, ErrPayCycleAlreadyProcessed),
			errors.Is(err, ErrKycRequired),
			errors.Is(err, ErrValidation),
			errors.Is(err, postgres.ErrNoAvailableFunds):
			// Deliberately skipped: handled, ineligible, or nothing left to split.
		default:
			return processed, err
		}
	}
	return processed, nil
}

// ReconcileStalePayouts asks the provider for the truth about beneficiary
// transfers left pending/retrying, then finalizes or re-drives them using the
// same idempotency key. Funds are only reversed when the provider reports a
// definitive failure.
func (o *SplitOrchestrator) ReconcileStalePayouts(ctx context.Context, olderThan time.Time, limit int) (int, error) {
	items, err := o.ledgerRepo.ListStalePayoutItems(ctx, olderThan, limit)
	if err != nil {
		return 0, err
	}

	reconciled := 0
	for _, item := range items {
		var snap struct {
			DestinationType string `json:"destination_type"`
			DestinationID   string `json:"destination_id"`
		}
		_ = json.Unmarshal(item.DestinationSnapshot, &snap)
		if snap.DestinationType != "BENEFICIARY" {
			continue
		}

		res, verifyErr := o.payments.VerifyTransferStatus(ctx, item.IdempotencyKey)
		if verifyErr == nil {
			switch res.Status {
			case ports.TransferSuccess:
				_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(ports.TransferSuccess), res.ProviderRef, "", item.AmountKobo)
				reconciled++
				continue
			case ports.TransferFailed:
				_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(ports.TransferFailed), res.ProviderRef, res.FailReason, item.AmountKobo)
				reconciled++
				continue
			default:
				// Provider says it is still in flight. Keep the funds reserved
				// and check again next tick.
				_, _ = o.ledgerRepo.IncrementPayoutRetry(ctx, item.ID)
				continue
			}
		}

		// The provider has no usable record. Re-drive the original instruction
		// with the same idempotency reference.
		attempts, err := o.ledgerRepo.IncrementPayoutRetry(ctx, item.ID)
		if err != nil {
			continue
		}
		if attempts > maxPayoutReconcileAttempts {
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(ports.TransferRetrying), "",
				fmt.Sprintf("transfer status could not be reconciled after %d attempts", attempts), item.AmountKobo)
			continue
		}

		ben, err := o.destRepo.GetBeneficiaryByID(ctx, item.UserID, snap.DestinationID)
		if err != nil {
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(ports.TransferFailed), "", "beneficiary not found", item.AmountKobo)
			reconciled++
			continue
		}
		plainAcct, err := o.destSvc.DecryptAccountNumber(ben.AccountNumberEncrypted)
		if err != nil {
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(ports.TransferFailed), "", "decryption error", item.AmountKobo)
			reconciled++
			continue
		}

		narration := "PaySplit Salary Allocation"
		if ben.Narration != nil && *ben.Narration != "" {
			narration = *ben.Narration
		}
		res, err = o.payments.InitiateTransfer(ctx, ports.PayoutRequest{
			IdempotencyKey: item.IdempotencyKey,
			AmountKobo:     item.AmountKobo,
			Currency:       "NGN",
			BankCode:       ben.BankCode,
			AccountNumber:  plainAcct,
			AccountName:    ben.AccountName,
			Narration:      narration,
		})
		if err != nil {
			_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(ports.TransferRetrying), "", err.Error(), item.AmountKobo)
			continue
		}

		_ = o.ledgerRepo.FinalizePayoutItem(ctx, item.ID, item.SalaryLedgerAcctID, string(res.Status), res.ProviderRef, res.FailReason, item.AmountKobo)
		if res.Status == ports.TransferSuccess || res.Status == ports.TransferFailed {
			reconciled++
		}
	}
	return reconciled, nil
}

// SendUpcomingSplitReminders emails users whose expected salary date is exactly
// withinDays away. This is an alert only; it never triggers a financial action.
func (o *SplitOrchestrator) SendUpcomingSplitReminders(ctx context.Context, withinDays int) (int, error) {
	if o.mailer == nil {
		return 0, nil
	}
	users, err := o.authRepo.ListUsersForSalaryReminders(ctx)
	if err != nil {
		return 0, err
	}

	now := time.Now().In(payrollLocation)
	since := now.Add(-20 * time.Hour)
	sent := 0
	for _, user := range users {
		if user.ExpectedSalaryDay == nil {
			continue
		}
		next := NextSalaryDate(now, int(*user.ExpectedSalaryDay))
		if DaysUntil(now, next) != withinDays {
			continue
		}
		if already, err := o.authRepo.HasAuditActionSince(ctx, user.ID, "UPCOMING_SPLIT_NOTIFIED", since); err == nil && already {
			continue
		}
		if err := o.mailer.Send(ctx, UpcomingSplitEmail(user.FirstName, user.Email, next.Format("Mon 2 Jan 2006"))); err != nil {
			continue
		}
		_ = o.authRepo.WriteAuditLog(ctx, &user.ID, user.Role, "UPCOMING_SPLIT_NOTIFIED", "USER", user.ID, "", map[string]any{
			"expected_date": next.Format("2006-01-02"),
		})
		sent++
	}
	return sent, nil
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
