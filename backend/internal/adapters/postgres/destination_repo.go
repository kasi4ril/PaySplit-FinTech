package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrDuplicateRuleForDestination = errors.New("this destination already has an assigned split rule")
	ErrWalletHasFunds              = errors.New("cannot archive wallet with non-zero balance")
)

type WalletRecord struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	LedgerAccountID string    `json:"ledger_account_id"`
	Name            string    `json:"name"`
	Category        string    `json:"category"`
	TargetKobo      *int64    `json:"target_kobo"`
	Description     *string   `json:"description"`
	BalanceKobo     int64     `json:"balance_kobo"`
	CreatedAt       time.Time `json:"created_at"`
}

type BeneficiaryRecord struct {
	ID                     string    `json:"id"`
	UserID                 string    `json:"user_id"`
	Name                   string    `json:"name"`
	Category               string    `json:"category"`
	BankCode               string    `json:"bank_code"`
	BankName               string    `json:"bank_name"`
	AccountNumberEncrypted string    `json:"-"`
	AccountNumberMasked    string    `json:"account_number_masked"`
	AccountName            string    `json:"account_name"`
	Narration              *string   `json:"narration"`
	CreatedAt              time.Time `json:"created_at"`
}

type SplitRuleRecord struct {
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	Name            string    `json:"name"`
	DestinationType string    `json:"destination_type"`
	WalletID        *string   `json:"wallet_id"`
	BeneficiaryID   *string   `json:"beneficiary_id"`
	AllocationType  string    `json:"allocation_type"`
	AllocationValue int64     `json:"allocation_value"`
	Priority        int       `json:"priority"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}

type DestinationRepository struct {
	pool *pgxpool.Pool
}

func NewDestinationRepository(pool *pgxpool.Pool) *DestinationRepository {
	return &DestinationRepository{pool: pool}
}

// CreateWallet atomically provisions a SAVINGS_WALLET ledger account and creates the Wallet.
func (r *DestinationRepository) CreateWallet(
	ctx context.Context, userID, name, category string, targetKobo *int64, description string,
) (WalletRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return WalletRecord{}, err
	}
	defer tx.Rollback(ctx)

	var ledgerAccID string
	err = tx.QueryRow(ctx, `
		INSERT INTO ledger_accounts (user_id, account_type, currency, status)
		VALUES ($1, 'SAVINGS_WALLET', 'NGN', 'ACTIVE')
		RETURNING id
	`, userID).Scan(&ledgerAccID)
	if err != nil {
		return WalletRecord{}, fmt.Errorf("create wallet ledger account: %w", err)
	}

	var w WalletRecord
	err = tx.QueryRow(ctx, `
		INSERT INTO wallets (user_id, ledger_account_id, name, category, target_kobo, description)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
		RETURNING id, user_id, ledger_account_id, name, category, target_kobo, description, created_at
	`, userID, ledgerAccID, name, category, targetKobo, description).Scan(
		&w.ID, &w.UserID, &w.LedgerAccountID, &w.Name, &w.Category, &w.TargetKobo, &w.Description, &w.CreatedAt,
	)
	if err != nil {
		return WalletRecord{}, fmt.Errorf("insert wallet: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return WalletRecord{}, err
	}
	w.BalanceKobo = 0
	return w, nil
}

// ListWallets derives each wallet's authoritative balance directly from ledger_lines.
func (r *DestinationRepository) ListWallets(ctx context.Context, userID string) ([]WalletRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			w.id, w.user_id, w.ledger_account_id, w.name, w.category, w.target_kobo, w.description, w.created_at,
			COALESCE(SUM(CASE WHEN ll.direction = 'CREDIT' THEN ll.amount_kobo ELSE -ll.amount_kobo END), 0) AS balance_kobo
		FROM wallets w
		LEFT JOIN ledger_lines ll ON ll.ledger_account_id = w.ledger_account_id
		WHERE w.user_id = $1 AND w.archived_at IS NULL
		GROUP BY w.id
		ORDER BY w.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []WalletRecord
	for rows.Next() {
		var w WalletRecord
		if err := rows.Scan(
			&w.ID, &w.UserID, &w.LedgerAccountID, &w.Name, &w.Category,
			&w.TargetKobo, &w.Description, &w.CreatedAt, &w.BalanceKobo,
		); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

func (r *DestinationRepository) GetWalletByID(ctx context.Context, userID, walletID string) (WalletRecord, error) {
	var w WalletRecord
	err := r.pool.QueryRow(ctx, `
		SELECT
			w.id, w.user_id, w.ledger_account_id, w.name, w.category, w.target_kobo, w.description, w.created_at,
			COALESCE(SUM(CASE WHEN ll.direction = 'CREDIT' THEN ll.amount_kobo ELSE -ll.amount_kobo END), 0) AS balance_kobo
		FROM wallets w
		LEFT JOIN ledger_lines ll ON ll.ledger_account_id = w.ledger_account_id
		WHERE w.id = $1 AND w.user_id = $2 AND w.archived_at IS NULL
		GROUP BY w.id
	`, walletID, userID).Scan(
		&w.ID, &w.UserID, &w.LedgerAccountID, &w.Name, &w.Category,
		&w.TargetKobo, &w.Description, &w.CreatedAt, &w.BalanceKobo,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WalletRecord{}, ErrNotFound
		}
		return WalletRecord{}, err
	}
	return w, nil
}

func (r *DestinationRepository) CreateBeneficiary(
	ctx context.Context, userID, name, category, bankCode, bankName, acctEncrypted, acctMasked, acctName, narration string,
) (BeneficiaryRecord, error) {
	var b BeneficiaryRecord
	err := r.pool.QueryRow(ctx, `
		INSERT INTO beneficiaries (
			user_id, name, category, bank_code, bank_name,
			account_number_encrypted, account_number_masked, account_name, narration
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''))
		RETURNING id, user_id, name, category, bank_code, bank_name,
		          account_number_encrypted, account_number_masked, account_name, narration, created_at
	`, userID, name, category, bankCode, bankName, acctEncrypted, acctMasked, acctName, narration).Scan(
		&b.ID, &b.UserID, &b.Name, &b.Category, &b.BankCode, &b.BankName,
		&b.AccountNumberEncrypted, &b.AccountNumberMasked, &b.AccountName, &b.Narration, &b.CreatedAt,
	)
	if err != nil {
		return BeneficiaryRecord{}, fmt.Errorf("insert beneficiary: %w", err)
	}
	return b, nil
}

func (r *DestinationRepository) ListBeneficiaries(ctx context.Context, userID string) ([]BeneficiaryRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, category, bank_code, bank_name,
		       account_number_encrypted, account_number_masked, account_name, narration, created_at
		FROM beneficiaries
		WHERE user_id = $1 AND archived_at IS NULL
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []BeneficiaryRecord
	for rows.Next() {
		var b BeneficiaryRecord
		if err := rows.Scan(
			&b.ID, &b.UserID, &b.Name, &b.Category, &b.BankCode, &b.BankName,
			&b.AccountNumberEncrypted, &b.AccountNumberMasked, &b.AccountName, &b.Narration, &b.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

func (r *DestinationRepository) GetBeneficiaryByID(ctx context.Context, userID, beneficiaryID string) (BeneficiaryRecord, error) {
	var b BeneficiaryRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, name, category, bank_code, bank_name,
		       account_number_encrypted, account_number_masked, account_name, narration, created_at
		FROM beneficiaries
		WHERE id = $1 AND user_id = $2 AND archived_at IS NULL
	`, beneficiaryID, userID).Scan(
		&b.ID, &b.UserID, &b.Name, &b.Category, &b.BankCode, &b.BankName,
		&b.AccountNumberEncrypted, &b.AccountNumberMasked, &b.AccountName, &b.Narration, &b.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BeneficiaryRecord{}, ErrNotFound
		}
		return BeneficiaryRecord{}, err
	}
	return b, nil
}

func (r *DestinationRepository) CreateSplitRule(
	ctx context.Context,
	userID, name, destType string,
	walletID, beneficiaryID *string,
	allocType string,
	allocValue int64,
	priority int,
	status string,
) (SplitRuleRecord, error) {
	var sr SplitRuleRecord
	err := r.pool.QueryRow(ctx, `
		INSERT INTO split_rules (
			user_id, name, destination_type, wallet_id, beneficiary_id,
			allocation_type, allocation_value, priority, status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, user_id, name, destination_type, wallet_id, beneficiary_id,
		          allocation_type, allocation_value, priority, status, created_at
	`, userID, name, destType, walletID, beneficiaryID, allocType, allocValue, priority, status).Scan(
		&sr.ID, &sr.UserID, &sr.Name, &sr.DestinationType, &sr.WalletID, &sr.BeneficiaryID,
		&sr.AllocationType, &sr.AllocationValue, &sr.Priority, &sr.Status, &sr.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return SplitRuleRecord{}, ErrDuplicateRuleForDestination
		}
		return SplitRuleRecord{}, fmt.Errorf("insert split rule: %w", err)
	}
	return sr, nil
}

func (r *DestinationRepository) ListSplitRules(ctx context.Context, userID string) ([]SplitRuleRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, destination_type, wallet_id, beneficiary_id,
		       allocation_type, allocation_value, priority, status, created_at
		FROM split_rules
		WHERE user_id = $1
		ORDER BY priority ASC, created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []SplitRuleRecord
	for rows.Next() {
		var sr SplitRuleRecord
		if err := rows.Scan(
			&sr.ID, &sr.UserID, &sr.Name, &sr.DestinationType, &sr.WalletID, &sr.BeneficiaryID,
			&sr.AllocationType, &sr.AllocationValue, &sr.Priority, &sr.Status, &sr.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, sr)
	}
	return list, rows.Err()
}

func (r *DestinationRepository) UpdateSplitRuleStatus(ctx context.Context, userID, ruleID, status string) (SplitRuleRecord, error) {
	var sr SplitRuleRecord
	err := r.pool.QueryRow(ctx, `
		UPDATE split_rules
		SET status = $3, updated_at = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING id, user_id, name, destination_type, wallet_id, beneficiary_id,
		          allocation_type, allocation_value, priority, status, created_at
	`, ruleID, userID, status).Scan(
		&sr.ID, &sr.UserID, &sr.Name, &sr.DestinationType, &sr.WalletID, &sr.BeneficiaryID,
		&sr.AllocationType, &sr.AllocationValue, &sr.Priority, &sr.Status, &sr.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SplitRuleRecord{}, ErrNotFound
		}
		return SplitRuleRecord{}, err
	}
	return sr, nil
}