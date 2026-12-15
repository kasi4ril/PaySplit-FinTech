package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// UnsplitPayIn is a confirmed salary credit whose automatic split has not run.
type UnsplitPayIn struct {
	JournalID  string
	UserID     string
	AmountKobo int64
	CreatedAt  time.Time
}

// StalePayoutItem is a beneficiary transfer that is still pending or retrying
// and therefore needs provider reconciliation.
type StalePayoutItem struct {
	ID                  string
	ExecutionID         string
	UserID              string
	SalaryLedgerAcctID  string
	IdempotencyKey      string
	Status              string
	AmountKobo          int64
	DestinationSnapshot []byte
	RetryCount          int
}

// ClaimPayCycle atomically claims (user, month). It returns claimed=false when
// another deposit already ran the cycle. A FAILED cycle, or a RUNNING cycle
// whose worker died over 10 minutes ago, may be reclaimed.
func (r *LedgerSplitRepository) ClaimPayCycle(ctx context.Context, userID string, cycleStart time.Time) (string, bool, error) {
	// Send the cycle as a date string; comparing a DATE column to a timestamptz
	// parameter would compare against midnight in the session timezone.
	cycleDate := cycleStart.Format("2006-01-02")

	var cycleID string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO pay_cycles (user_id, cycle_start, status)
		VALUES ($1, $2::date, 'RUNNING')
		ON CONFLICT (user_id, cycle_start) DO NOTHING
		RETURNING id
	`, userID, cycleDate).Scan(&cycleID)
	if err == nil {
		return cycleID, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}

	err = r.pool.QueryRow(ctx, `
		UPDATE pay_cycles
		SET status = 'RUNNING', failure_reason = NULL, updated_at = NOW()
		WHERE user_id = $1 AND cycle_start = $2::date
		  AND (
		        status = 'FAILED'
		        OR (status = 'RUNNING' AND updated_at < NOW() - INTERVAL '10 minutes')
		      )
		RETURNING id
	`, userID, cycleDate).Scan(&cycleID)
	if err == nil {
		return cycleID, true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return "", false, err
}

// CompletePayCycle links the split execution to the cycle. Split executions use
// SUCCESS while cycles use COMPLETED, so the status is mapped explicitly.
func (r *LedgerSplitRepository) CompletePayCycle(ctx context.Context, cycleID, executionID, salaryJournalID, status string) error {
	cycleStatus := "COMPLETED"
	switch status {
	case "PARTIALLY_COMPLETED":
		cycleStatus = "PARTIALLY_COMPLETED"
	case "FAILED":
		cycleStatus = "FAILED"
	case "PENDING":
		cycleStatus = "RUNNING"
	}

	_, err := r.pool.Exec(ctx, `
		UPDATE pay_cycles
		SET status = $2,
		    split_execution_id = $3,
		    salary_journal_id = $4,
		    failure_reason = NULL,
		    updated_at = NOW()
		WHERE id = $1
	`, cycleID, cycleStatus, executionID, salaryJournalID)
	return err
}

// FailPayCycle releases the claim so a later retry or sweep can try again.
func (r *LedgerSplitRepository) FailPayCycle(ctx context.Context, cycleID, reason string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE pay_cycles
		SET status = 'FAILED', failure_reason = $2, updated_at = NOW()
		WHERE id = $1
	`, cycleID, reason)
	return err
}

// MarkPayInSplitState records that a salary credit was deliberately not split
// (for example a second deposit in an already-processed cycle). Journal entries
// are immutable by trigger, so the marker lives in its own table. The sweep
// skips marked journals instead of rediscovering them forever.
func (r *LedgerSplitRepository) MarkPayInSplitState(ctx context.Context, journalID, state string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO salary_payin_marks (journal_id, state)
		VALUES ($1, $2)
		ON CONFLICT (journal_id) DO UPDATE SET state = EXCLUDED.state
	`, journalID, state)
	return err
}

// ListUnsplitSalaryPayIns returns confirmed salary credits that have no split
// execution and have not been deliberately marked as skipped.
func (r *LedgerSplitRepository) ListUnsplitSalaryPayIns(ctx context.Context, olderThan time.Time, limit int) ([]UnsplitPayIn, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT je.id, je.metadata->>'user_id', ll.amount_kobo, je.created_at
		FROM journal_entries je
		JOIN ledger_lines ll ON ll.journal_entry_id = je.id AND ll.direction = 'CREDIT'
		LEFT JOIN split_executions se ON se.salary_journal_id = je.id
		LEFT JOIN salary_payin_marks m ON m.journal_id = je.id
		WHERE je.entry_type = 'SALARY_PAYIN'
		  AND je.created_at < $1
		  AND se.id IS NULL
		  AND m.journal_id IS NULL
		ORDER BY je.created_at ASC
		LIMIT $2
	`, olderThan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []UnsplitPayIn
	for rows.Next() {
		var item UnsplitPayIn
		var userID *string
		if err := rows.Scan(&item.JournalID, &userID, &item.AmountKobo, &item.CreatedAt); err != nil {
			return nil, err
		}
		if userID == nil || *userID == "" {
			continue
		}
		item.UserID = *userID
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListStalePayoutItems returns beneficiary transfers left pending/retrying.
func (r *LedgerSplitRepository) ListStalePayoutItems(ctx context.Context, olderThan time.Time, limit int) ([]StalePayoutItem, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT sei.id, sei.execution_id, se.user_id, va.ledger_account_id,
		       sei.idempotency_key, sei.status, sei.actual_kobo,
		       sei.destination_snapshot, sei.retry_count
		FROM split_execution_items sei
		JOIN split_executions se ON se.id = sei.execution_id
		JOIN virtual_accounts va ON va.user_id = se.user_id
		WHERE sei.status IN ('PENDING', 'RETRYING')
		  AND sei.updated_at < $1
		ORDER BY sei.updated_at ASC
		LIMIT $2
	`, olderThan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StalePayoutItem
	for rows.Next() {
		var item StalePayoutItem
		if err := rows.Scan(
			&item.ID, &item.ExecutionID, &item.UserID, &item.SalaryLedgerAcctID,
			&item.IdempotencyKey, &item.Status, &item.AmountKobo,
			&item.DestinationSnapshot, &item.RetryCount,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// IncrementPayoutRetry records one reconciliation attempt and returns the new
// count.
func (r *LedgerSplitRepository) IncrementPayoutRetry(ctx context.Context, itemID string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `
		UPDATE split_execution_items
		SET retry_count = retry_count + 1, updated_at = NOW()
		WHERE id = $1
		RETURNING retry_count
	`, itemID).Scan(&count)
	return count, err
}
