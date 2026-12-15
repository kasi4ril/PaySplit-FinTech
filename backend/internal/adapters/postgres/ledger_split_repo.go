package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shwarjikhatang/paysplit/backend/internal/domain"
)

const (
	SysExternalClearingID = "00000000-0000-0000-0000-000000000001"
	SysPayoutClearingID   = "00000000-0000-0000-0000-000000000002"
)

var (
	ErrDuplicateWebhook      = errors.New("webhook event already processed")
	ErrDuplicateSplitForPay  = errors.New("salary deposit has already been split")
	ErrNoAvailableFunds      = errors.New("no available salary funds to split")
	ErrInsufficientWalletBal = errors.New("amount exceeds available wallet balance")
)

type ExecutionItemRecord struct {
	ID                  string          `json:"id"`
	ExecutionID         string          `json:"execution_id"`
	SplitRuleID         *string         `json:"split_rule_id"`
	DestinationSnapshot json.RawMessage `json:"destination_snapshot"`
	Priority            int             `json:"priority"`
	RequestedKobo       int64           `json:"requested_kobo"`
	ActualKobo          int64           `json:"actual_kobo"`
	Status              string          `json:"status"`
	SkipOrFailReason    *string         `json:"skip_or_fail_reason"`
	IdempotencyKey      string          `json:"idempotency_key"`
	JournalEntryID      *string         `json:"journal_entry_id"`
	ProviderRef         *string         `json:"provider_ref"`
}

type SplitExecutionRecord struct {
	ID               string                `json:"id"`
	UserID           string                `json:"user_id"`
	TriggerType      string                `json:"trigger_type"`
	SalaryJournalID  *string               `json:"salary_journal_id"`
	SourceAmountKobo int64                 `json:"source_amount_kobo"`
	AllocatedKobo    int64                 `json:"allocated_kobo"`
	RemainingKobo    int64                 `json:"remaining_kobo"`
	Status           string                `json:"status"`
	CreatedAt        time.Time             `json:"created_at"`
	Items            []ExecutionItemRecord `json:"items"`
}

type LedgerTransactionView struct {
	ID          string    `json:"id"`
	Reference   string    `json:"reference"`
	EntryType   string    `json:"entry_type"`
	Description string    `json:"description"`
	AmountKobo  int64     `json:"amount_kobo"`
	Direction   string    `json:"direction"`
	AccountType string    `json:"account_type"`
	CreatedAt   time.Time `json:"created_at"`
}

type LedgerSplitRepository struct {
	pool *pgxpool.Pool
}

func NewLedgerSplitRepository(pool *pgxpool.Pool) *LedgerSplitRepository {
	return &LedgerSplitRepository{pool: pool}
}

// GetLedgerAccountBalance returns the authoritative balance (CREDITS - DEBITS) in kobo.
func (r *LedgerSplitRepository) GetLedgerAccountBalance(ctx context.Context, ledgerAccountID string) (int64, error) {
	var bal int64
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE -amount_kobo END), 0)
		FROM ledger_lines
		WHERE ledger_account_id = $1
	`, ledgerAccountID).Scan(&bal)
	return bal, err
}

// RecordWebhookEvent inserts an inbound provider event idempotently before processing.
func (r *LedgerSplitRepository) RecordWebhookEvent(ctx context.Context, provider, eventID, eventType string, rawPayload []byte) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO webhook_events (provider, provider_event_id, event_type, payload)
		VALUES ($1, $2, $3, $4)
	`, provider, eventID, eventType, rawPayload)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicateWebhook
		}
		return err
	}
	return nil
}

// DeleteWebhookEvent removes a recorded event so a failed processing attempt
// can be retried by the provider. It is the compensating action when handling
// fails after the dedupe row was written.
func (r *LedgerSplitRepository) DeleteWebhookEvent(ctx context.Context, provider, eventID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM webhook_events WHERE provider = $1 AND provider_event_id = $2
	`, provider, eventID)
	return err
}

// PostBalancedJournalTx writes a validated zero-sum journal entry inside an existing SQL transaction.
func PostBalancedJournalTx(ctx context.Context, tx pgx.Tx, entry domain.JournalEntry, meta map[string]any) (string, error) {
	if _, err := domain.NewBalancedJournal(entry.Reference, entry.EntryType, entry.IdempotencyKey, entry.Description, entry.Lines); err != nil {
		return "", err
	}

	rawMeta, _ := json.Marshal(meta)
	var journalID string
	err := tx.QueryRow(ctx, `
		INSERT INTO journal_entries (reference, entry_type, idempotency_key, description, metadata)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, entry.Reference, entry.EntryType, entry.IdempotencyKey, entry.Description, rawMeta).Scan(&journalID)
	if err != nil {
		return "", fmt.Errorf("insert journal entry: %w", err)
	}

	for _, line := range entry.Lines {
		_, err := tx.Exec(ctx, `
			INSERT INTO ledger_lines (journal_entry_id, ledger_account_id, direction, amount_kobo)
			VALUES ($1, $2, $3, $4)
		`, journalID, line.LedgerAccountID, string(line.Direction), line.AmountKobo)
		if err != nil {
			return "", fmt.Errorf("insert ledger line: %w", err)
		}
	}
	return journalID, nil
}

// CreditSalaryPayIn atomically credits the user's SALARY_COLLECTION ledger account from SYSTEM_EXTERNAL_CLEARING.
func (r *LedgerSplitRepository) CreditSalaryPayIn(
	ctx context.Context,
	userID, salaryLedgerAcctID, idempotencyKey, providerTxRef string,
	amountKobo int64,
	sourceLabel string,
) (string, error) {
	// Replays (provider webhook retries) must return the original journal rather
	// than fail, so callers can continue to the split/cycle step safely.
	var existing string
	err := r.pool.QueryRow(ctx, `SELECT id FROM journal_entries WHERE idempotency_key = $1`, idempotencyKey).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	ref := fmt.Sprintf("SAL-%d-%s", time.Now().UnixNano(), userID[:8])
	entry := domain.JournalEntry{
		Reference:      ref,
		EntryType:      "SALARY_PAYIN",
		IdempotencyKey: idempotencyKey,
		Description:    fmt.Sprintf("Salary received (%s)", sourceLabel),
		Lines: []domain.LedgerLine{
			{LedgerAccountID: SysExternalClearingID, Direction: domain.Debit, AmountKobo: amountKobo},
			{LedgerAccountID: salaryLedgerAcctID, Direction: domain.Credit, AmountKobo: amountKobo},
		},
	}

	journalID, err := PostBalancedJournalTx(ctx, tx, entry, map[string]any{
		"user_id":         userID,
		"provider_tx_ref": providerTxRef,
		"source":          sourceLabel,
	})
	if err != nil {
		// Lost a race with a concurrent replay: roll back and return the winner.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			_ = tx.Rollback(ctx)
			if lookupErr := r.pool.QueryRow(ctx, `SELECT id FROM journal_entries WHERE idempotency_key = $1`, idempotencyKey).Scan(&existing); lookupErr == nil {
				return existing, nil
			}
		}
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return journalID, nil
}

// ExecuteSplitAtomic locks the user's SALARY_COLLECTION account, evaluates active rules,
// posts all ledger movements atomically, and records the execution breakdown.
func (r *LedgerSplitRepository) ExecuteSplitAtomic(
	ctx context.Context,
	userID string,
	salaryLedgerAcctID string,
	triggerType string,
	salaryJournalID *string,
	originalSalaryKoboOverride *int64,
	initiatedBy *string,
) (SplitExecutionRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return SplitExecutionRecord{}, err
	}
	defer tx.Rollback(ctx)

	// 1. Acquire exclusive row lock on the salary ledger account to prevent concurrent double-splits
	var lockedAcctID string
	if err := tx.QueryRow(ctx, `
		SELECT id FROM ledger_accounts WHERE id = $1 FOR UPDATE
	`, salaryLedgerAcctID).Scan(&lockedAcctID); err != nil {
		return SplitExecutionRecord{}, fmt.Errorf("lock salary account: %w", err)
	}

	// 2. Compute authoritative spendable balance inside the lock
	var availableKobo int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE -amount_kobo END), 0)
		FROM ledger_lines
		WHERE ledger_account_id = $1
	`, salaryLedgerAcctID).Scan(&availableKobo); err != nil {
		return SplitExecutionRecord{}, err
	}
	if availableKobo <= 0 {
		return SplitExecutionRecord{}, ErrNoAvailableFunds
	}

	baseSalaryKobo := availableKobo
	if originalSalaryKoboOverride != nil && *originalSalaryKoboOverride > 0 {
		baseSalaryKobo = *originalSalaryKoboOverride
	}

	// 3. Load user's split rules
	rows, err := tx.Query(ctx, `
		SELECT id, user_id, name, destination_type, wallet_id, beneficiary_id,
		       allocation_type, allocation_value, priority, status, created_at
		FROM split_rules
		WHERE user_id = $1
		ORDER BY priority ASC, created_at ASC
	`, userID)
	if err != nil {
		return SplitExecutionRecord{}, err
	}

	var domainRules []domain.SplitRule
	ruleMetaMap := make(map[string]SplitRuleRecord)
	for rows.Next() {
		var sr SplitRuleRecord
		if err := rows.Scan(
			&sr.ID, &sr.UserID, &sr.Name, &sr.DestinationType, &sr.WalletID, &sr.BeneficiaryID,
			&sr.AllocationType, &sr.AllocationValue, &sr.Priority, &sr.Status, &sr.CreatedAt,
		); err != nil {
			rows.Close()
			return SplitExecutionRecord{}, err
		}
		ruleMetaMap[sr.ID] = sr
		destID := ""
		if sr.WalletID != nil {
			destID = *sr.WalletID
		} else if sr.BeneficiaryID != nil {
			destID = *sr.BeneficiaryID
		}
		domainRules = append(domainRules, domain.SplitRule{
			ID:              sr.ID,
			UserID:          sr.UserID,
			Name:            sr.Name,
			DestinationType: domain.DestinationType(sr.DestinationType),
			DestinationID:   destID,
			AllocationType:  domain.AllocationType(sr.AllocationType),
			AllocationValue: sr.AllocationValue,
			Priority:        sr.Priority,
			Status:          domain.RuleStatus(sr.Status),
			CreatedAt:       sr.CreatedAt,
		})
	}
	rows.Close()

	// 4. Evaluate deterministic split plan using pure domain engine
	plan, err := domain.EvaluateSplit(baseSalaryKobo, availableKobo, domainRules)
	if err != nil {
		return SplitExecutionRecord{}, err
	}

	// 5. Insert split_executions header (UNIQUE salary_journal_id blocks duplicate auto-splits)
	var execRec SplitExecutionRecord
	err = tx.QueryRow(ctx, `
		INSERT INTO split_executions (
			user_id, trigger_type, salary_journal_id, source_amount_kobo,
			allocated_kobo, remaining_kobo, status, initiated_by, completed_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		RETURNING id, user_id, trigger_type, salary_journal_id, source_amount_kobo,
		          allocated_kobo, remaining_kobo, status, created_at
	`, userID, triggerType, salaryJournalID, plan.SourceSalaryKobo,
		plan.TotalAllocated, plan.RemainingKobo, string(plan.OverallStatus), initiatedBy).Scan(
		&execRec.ID, &execRec.UserID, &execRec.TriggerType, &execRec.SalaryJournalID,
		&execRec.SourceAmountKobo, &execRec.AllocatedKobo, &execRec.RemainingKobo,
		&execRec.Status, &execRec.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return SplitExecutionRecord{}, ErrDuplicateSplitForPay
		}
		return SplitExecutionRecord{}, fmt.Errorf("insert split execution: %w", err)
	}

	// 6. Post ledger journal entries and execution items for each evaluated rule
	for _, item := range plan.Items {
		idemKey := fmt.Sprintf("split_%s_rule_%s", execRec.ID, item.RuleID)
		snapshotBytes, _ := json.Marshal(map[string]any{
			"rule_name":        item.RuleName,
			"destination_type": item.DestinationType,
			"destination_id":   item.DestinationID,
		})

		if item.Status == domain.ItemSkippedInsufficientFund {
			var recItem ExecutionItemRecord
			err := tx.QueryRow(ctx, `
				INSERT INTO split_execution_items (
					execution_id, split_rule_id, destination_snapshot, priority,
					requested_kobo, actual_kobo, status, skip_or_fail_reason, idempotency_key
				)
				VALUES ($1, $2, $3, $4, $5, 0, 'SKIPPED_INSUFFICIENT_FUNDS', $6, $7)
				RETURNING id, execution_id, split_rule_id, destination_snapshot, priority,
				          requested_kobo, actual_kobo, status, skip_or_fail_reason, idempotency_key
			`, execRec.ID, item.RuleID, snapshotBytes, item.Priority,
				item.RequestedKobo, item.SkipReason, idemKey).Scan(
				&recItem.ID, &recItem.ExecutionID, &recItem.SplitRuleID, &recItem.DestinationSnapshot,
				&recItem.Priority, &recItem.RequestedKobo, &recItem.ActualKobo,
				&recItem.Status, &recItem.SkipOrFailReason, &recItem.IdempotencyKey,
			)
			if err != nil {
				return SplitExecutionRecord{}, err
			}
			execRec.Items = append(execRec.Items, recItem)
			continue
		}

		// Funded item: debit SALARY_COLLECTION and credit either SAVINGS_WALLET or SYSTEM_PAYOUT_CLEARING
		var targetLedgerID string
		var entryType string
		var itemStatus string

		if item.DestinationType == domain.DestinationWallet {
			if err := tx.QueryRow(ctx, `SELECT ledger_account_id FROM wallets WHERE id = $1`, item.DestinationID).Scan(&targetLedgerID); err != nil {
				return SplitExecutionRecord{}, err
			}
			entryType = "WALLET_ALLOCATION"
			itemStatus = "SUCCESS"
		} else {
			targetLedgerID = SysPayoutClearingID
			entryType = "BENEFICIARY_PAYOUT"
			itemStatus = "PENDING" // Will be dispatched to PaymentProvider immediately after commit
		}

		journalRef := fmt.Sprintf("SPL-%s-%s", execRec.ID[:8], item.RuleID[:8])
		jID, err := PostBalancedJournalTx(ctx, tx, domain.JournalEntry{
			Reference:      journalRef,
			EntryType:      entryType,
			IdempotencyKey: idemKey,
			Description:    fmt.Sprintf("Split allocation: %s", item.RuleName),
			Lines: []domain.LedgerLine{
				{LedgerAccountID: salaryLedgerAcctID, Direction: domain.Debit, AmountKobo: item.AllocatedKobo},
				{LedgerAccountID: targetLedgerID, Direction: domain.Credit, AmountKobo: item.AllocatedKobo},
			},
		}, map[string]any{
			"execution_id":     execRec.ID,
			"rule_id":          item.RuleID,
			"destination_type": item.DestinationType,
			"destination_id":   item.DestinationID,
		})
		if err != nil {
			return SplitExecutionRecord{}, err
		}

		var recItem ExecutionItemRecord
		err = tx.QueryRow(ctx, `
			INSERT INTO split_execution_items (
				execution_id, split_rule_id, destination_snapshot, priority,
				requested_kobo, actual_kobo, status, idempotency_key, journal_entry_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id, execution_id, split_rule_id, destination_snapshot, priority,
			          requested_kobo, actual_kobo, status, skip_or_fail_reason, idempotency_key, journal_entry_id
		`, execRec.ID, item.RuleID, snapshotBytes, item.Priority,
			item.RequestedKobo, item.AllocatedKobo, itemStatus, idemKey, jID).Scan(
			&recItem.ID, &recItem.ExecutionID, &recItem.SplitRuleID, &recItem.DestinationSnapshot,
			&recItem.Priority, &recItem.RequestedKobo, &recItem.ActualKobo,
			&recItem.Status, &recItem.SkipOrFailReason, &recItem.IdempotencyKey, &recItem.JournalEntryID,
		)
		if err != nil {
			return SplitExecutionRecord{}, err
		}
		execRec.Items = append(execRec.Items, recItem)
	}

	if err := tx.Commit(ctx); err != nil {
		return SplitExecutionRecord{}, err
	}
	return execRec, nil
}

// FinalizePayoutItem updates a beneficiary transfer item and posts a compensating PAYOUT_REVERSAL if failed.
func (r *LedgerSplitRepository) FinalizePayoutItem(
	ctx context.Context,
	itemID, salaryLedgerAcctID, status, providerRef, failReason string,
	amountKobo int64,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var execID string
	err = tx.QueryRow(ctx, `
		UPDATE split_execution_items
		SET status = $2,
		    provider_ref = NULLIF($3, ''),
		    skip_or_fail_reason = NULLIF($4, ''),
		    updated_at = NOW()
		WHERE id = $1
		RETURNING execution_id
	`, itemID, status, providerRef, failReason).Scan(&execID)
	if err != nil {
		return err
	}

	if status == "FAILED" {
		// Compensating double-entry reversal restores funds back to the user's Salary Collection Account
		revIdem := fmt.Sprintf("rev_item_%s", itemID)
		_, err := PostBalancedJournalTx(ctx, tx, domain.JournalEntry{
			Reference:      fmt.Sprintf("REV-%s", itemID[:8]),
			EntryType:      "PAYOUT_REVERSAL",
			IdempotencyKey: revIdem,
			Description:    fmt.Sprintf("Reversal of failed beneficiary transfer (%s)", failReason),
			Lines: []domain.LedgerLine{
				{LedgerAccountID: SysPayoutClearingID, Direction: domain.Debit, AmountKobo: amountKobo},
				{LedgerAccountID: salaryLedgerAcctID, Direction: domain.Credit, AmountKobo: amountKobo},
			},
		}, map[string]any{"execution_item_id": itemID, "reason": failReason})
		if err != nil {
			return err
		}

		// Recompute execution overall status to PARTIALLY_COMPLETED / FAILED
		_, _ = tx.Exec(ctx, `
			UPDATE split_executions
			SET status = CASE WHEN allocated_kobo > $2 THEN 'PARTIALLY_COMPLETED' ELSE 'FAILED' END,
			    allocated_kobo = GREATEST(0, allocated_kobo - $2),
			    remaining_kobo = remaining_kobo + $2
			WHERE id = $1
		`, execID, amountKobo)
	}

	return tx.Commit(ctx)
}

// MoveWalletToSalaryAccount atomically moves funds from a user's Wallet back to their Salary Collection Account (FR-11).
func (r *LedgerSplitRepository) MoveWalletToSalaryAccount(
	ctx context.Context,
	userID, walletLedgerAcctID, salaryLedgerAcctID, idempotencyKey string,
	amountKobo int64,
) (string, error) {
	if amountKobo <= 0 {
		return "", domain.ErrInvalidAmount
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	// Lock source wallet ledger account
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM ledger_accounts WHERE id = $1 FOR UPDATE`, walletLedgerAcctID).Scan(&lockedID); err != nil {
		return "", err
	}

	var walletBal int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE -amount_kobo END), 0)
		FROM ledger_lines WHERE ledger_account_id = $1
	`, walletLedgerAcctID).Scan(&walletBal); err != nil {
		return "", err
	}

	if amountKobo > walletBal {
		return "", ErrInsufficientWalletBal
	}

	journalID, err := PostBalancedJournalTx(ctx, tx, domain.JournalEntry{
		Reference:      fmt.Sprintf("W2S-%d-%s", time.Now().UnixNano(), userID[:8]),
		EntryType:      "WALLET_TO_SALARY_MOVE",
		IdempotencyKey: idempotencyKey,
		Description:    "Internal movement from Wallet to Salary Collection Account",
		Lines: []domain.LedgerLine{
			{LedgerAccountID: walletLedgerAcctID, Direction: domain.Debit, AmountKobo: amountKobo},
			{LedgerAccountID: salaryLedgerAcctID, Direction: domain.Credit, AmountKobo: amountKobo},
		},
	}, map[string]any{"user_id": userID})
	if err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return journalID, nil
}

func (r *LedgerSplitRepository) ListUserTransactions(ctx context.Context, userID string) ([]LedgerTransactionView, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT je.id, je.reference, je.entry_type, je.description, ll.amount_kobo, ll.direction, la.account_type, je.created_at
		FROM ledger_lines ll
		JOIN journal_entries je ON je.id = ll.journal_entry_id
		JOIN ledger_accounts la ON la.id = ll.ledger_account_id
		WHERE la.user_id = $1
		ORDER BY je.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []LedgerTransactionView
	for rows.Next() {
		var item LedgerTransactionView
		if err := rows.Scan(
			&item.ID, &item.Reference, &item.EntryType, &item.Description,
			&item.AmountKobo, &item.Direction, &item.AccountType, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (r *LedgerSplitRepository) ListUserSplitExecutions(ctx context.Context, userID string) ([]SplitExecutionRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, trigger_type, salary_journal_id, source_amount_kobo,
		       allocated_kobo, remaining_kobo, status, created_at
		FROM split_executions
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var execs []SplitExecutionRecord
	for rows.Next() {
		var e SplitExecutionRecord
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.TriggerType, &e.SalaryJournalID,
			&e.SourceAmountKobo, &e.AllocatedKobo, &e.RemainingKobo, &e.Status, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		execs = append(execs, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range execs {
		itemRows, err := r.pool.Query(ctx, `
			SELECT id, execution_id, split_rule_id, destination_snapshot, priority,
			       requested_kobo, actual_kobo, status, skip_or_fail_reason, idempotency_key, journal_entry_id, provider_ref
			FROM split_execution_items
			WHERE execution_id = $1
			ORDER BY priority ASC
		`, execs[i].ID)
		if err != nil {
			return nil, err
		}
		for itemRows.Next() {
			var it ExecutionItemRecord
			if err := itemRows.Scan(
				&it.ID, &it.ExecutionID, &it.SplitRuleID, &it.DestinationSnapshot, &it.Priority,
				&it.RequestedKobo, &it.ActualKobo, &it.Status, &it.SkipOrFailReason,
				&it.IdempotencyKey, &it.JournalEntryID, &it.ProviderRef,
			); err != nil {
				itemRows.Close()
				return nil, err
			}
			execs[i].Items = append(execs[i].Items, it)
		}
		itemRows.Close()
	}

	return execs, nil
}
