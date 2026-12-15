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

type KycRecord struct {
	ID                string
	UserID            string
	Region            string
	IDType            *string
	IDMasked          *string
	IDNumberEncrypted *string
	Provider          string
	ProviderRef       *string
	LivenessStatus    string
	Status            string
	RejectionReason   *string
	VerifiedAt        *time.Time
}

type VirtualAccountRecord struct {
	ID                 string
	UserID             string
	LedgerAccountID    string
	Provider           string
	ProviderAccountRef string
	AccountNumber      string
	AccountName        string
	BankName           string
	BankCode           *string
	Status             string
}

type KycBankingRepository struct {
	pool *pgxpool.Pool
}

func NewKycBankingRepository(pool *pgxpool.Pool) *KycBankingRepository {
	return &KycBankingRepository{pool: pool}
}

func (r *KycBankingRepository) GetKycByUserID(ctx context.Context, userID string) (KycRecord, error) {
	var rec KycRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, region, id_type, id_masked, id_number_encrypted, provider, provider_ref, liveness_status, status, rejection_reason, verified_at
		FROM kyc_records
		WHERE user_id = $1
	`, userID).Scan(
		&rec.ID, &rec.UserID, &rec.Region, &rec.IDType, &rec.IDMasked, &rec.IDNumberEncrypted,
		&rec.Provider, &rec.ProviderRef, &rec.LivenessStatus, &rec.Status,
		&rec.RejectionReason, &rec.VerifiedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return KycRecord{}, ErrNotFound
		}
		return KycRecord{}, err
	}
	return rec, nil
}

func (r *KycBankingRepository) SaveKycSubmission(
	ctx context.Context,
	userID, region, idType, idHash, idMasked, idNumberEncrypted, provider, providerRef, livenessStatus, status, reason string,
) (KycRecord, error) {
	var verifiedAt *time.Time
	if status == "APPROVED" {
		now := time.Now().UTC()
		verifiedAt = &now
	}

	var rec KycRecord
	err := r.pool.QueryRow(ctx, `
		UPDATE kyc_records
		SET region = $2,
		    id_type = $3,
		    id_hash = $4,
		    id_masked = $5,
		    id_number_encrypted = NULLIF($6, ''),
		    provider = $7,
		    provider_ref = $8,
		    liveness_status = $9,
		    status = $10,
		    rejection_reason = NULLIF($11, ''),
		    verified_at = COALESCE($12, verified_at),
		    updated_at = NOW()
		WHERE user_id = $1
		RETURNING id, user_id, region, id_type, id_masked, id_number_encrypted, provider, provider_ref, liveness_status, status, rejection_reason, verified_at
	`, userID, region, idType, idHash, idMasked, idNumberEncrypted, provider, providerRef, livenessStatus, status, reason, verifiedAt).Scan(
		&rec.ID, &rec.UserID, &rec.Region, &rec.IDType, &rec.IDMasked, &rec.IDNumberEncrypted,
		&rec.Provider, &rec.ProviderRef, &rec.LivenessStatus, &rec.Status,
		&rec.RejectionReason, &rec.VerifiedAt,
	)
	if err != nil {
		return KycRecord{}, fmt.Errorf("update kyc record: %w", err)
	}
	return rec, nil
}

// RecordWebhookEvent inserts an inbound verification event idempotently. The
// webhook_events table is shared across providers; duplicates are rejected so
// a retried delivery cannot re-apply a status change.
func (r *KycBankingRepository) RecordWebhookEvent(ctx context.Context, provider, eventID, eventType string, rawPayload []byte) error {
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

func (r *KycBankingRepository) UpdateKycStatusByProviderRef(
	ctx context.Context,
	providerRef, livenessStatus, status, reason string,
) (KycRecord, error) {
	var verifiedAt *time.Time
	if status == "APPROVED" {
		now := time.Now().UTC()
		verifiedAt = &now
	}

	var rec KycRecord
	err := r.pool.QueryRow(ctx, `
		UPDATE kyc_records
		SET liveness_status = $2,
		    status = $3,
		    rejection_reason = NULLIF($4, ''),
		    verified_at = COALESCE($5, verified_at),
		    updated_at = NOW()
		WHERE provider_ref = $1
		RETURNING id, user_id, region, id_type, id_masked, id_number_encrypted, provider, provider_ref, liveness_status, status, rejection_reason, verified_at
	`, providerRef, livenessStatus, status, reason, verifiedAt).Scan(
		&rec.ID, &rec.UserID, &rec.Region, &rec.IDType, &rec.IDMasked, &rec.IDNumberEncrypted,
		&rec.Provider, &rec.ProviderRef, &rec.LivenessStatus, &rec.Status,
		&rec.RejectionReason, &rec.VerifiedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return KycRecord{}, ErrNotFound
		}
		return KycRecord{}, err
	}
	return rec, nil
}

func (r *KycBankingRepository) GetVirtualAccountByUserID(ctx context.Context, userID string) (VirtualAccountRecord, error) {
	var va VirtualAccountRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, ledger_account_id, provider, provider_account_ref, account_number, account_name, bank_name, bank_code, status
		FROM virtual_accounts
		WHERE user_id = $1
	`, userID).Scan(
		&va.ID, &va.UserID, &va.LedgerAccountID, &va.Provider, &va.ProviderAccountRef,
		&va.AccountNumber, &va.AccountName, &va.BankName, &va.BankCode, &va.Status,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VirtualAccountRecord{}, ErrNotFound
		}
		return VirtualAccountRecord{}, err
	}
	return va, nil
}

// GetVirtualAccountByProviderRef resolves the salary account a provider
// webhook refers to, which is how an incoming credit is attributed to a user.
func (r *KycBankingRepository) GetVirtualAccountByProviderRef(ctx context.Context, providerRef string) (VirtualAccountRecord, error) {
	var va VirtualAccountRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, ledger_account_id, provider, provider_account_ref, account_number, account_name, bank_name, bank_code, status
		FROM virtual_accounts
		WHERE provider_account_ref = $1
	`, providerRef).Scan(
		&va.ID, &va.UserID, &va.LedgerAccountID, &va.Provider, &va.ProviderAccountRef,
		&va.AccountNumber, &va.AccountName, &va.BankName, &va.BankCode, &va.Status,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return VirtualAccountRecord{}, ErrNotFound
		}
		return VirtualAccountRecord{}, err
	}
	return va, nil
}

// CreateSalaryVirtualAccount atomically creates the user's SALARY_COLLECTION ledger account
// and saves the provisioned virtual collection account.
func (r *KycBankingRepository) CreateSalaryVirtualAccount(
	ctx context.Context,
	userID, provider, providerRef, accountNumber, accountName, bankName, bankCode string,
) (VirtualAccountRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return VirtualAccountRecord{}, err
	}
	defer tx.Rollback(ctx)

	// Return existing virtual account idempotently if already provisioned
	var existing VirtualAccountRecord
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, ledger_account_id, provider, provider_account_ref, account_number, account_name, bank_name, bank_code, status
		FROM virtual_accounts
		WHERE user_id = $1
	`, userID).Scan(
		&existing.ID, &existing.UserID, &existing.LedgerAccountID, &existing.Provider, &existing.ProviderAccountRef,
		&existing.AccountNumber, &existing.AccountName, &existing.BankName, &existing.BankCode, &existing.Status,
	)
	if err == nil {
		return existing, nil
	}

	var ledgerAccID string
	err = tx.QueryRow(ctx, `
		INSERT INTO ledger_accounts (user_id, account_type, currency, status)
		VALUES ($1, 'SALARY_COLLECTION', 'NGN', 'ACTIVE')
		RETURNING id
	`, userID).Scan(&ledgerAccID)
	if err != nil {
		return VirtualAccountRecord{}, fmt.Errorf("create salary ledger account: %w", err)
	}

	var va VirtualAccountRecord
	err = tx.QueryRow(ctx, `
		INSERT INTO virtual_accounts (
			user_id, ledger_account_id, provider, provider_account_ref, account_number, account_name, bank_name, bank_code, status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), 'ACTIVE')
		RETURNING id, user_id, ledger_account_id, provider, provider_account_ref, account_number, account_name, bank_name, bank_code, status
	`, userID, ledgerAccID, provider, providerRef, accountNumber, accountName, bankName, bankCode).Scan(
		&va.ID, &va.UserID, &va.LedgerAccountID, &va.Provider, &va.ProviderAccountRef,
		&va.AccountNumber, &va.AccountName, &va.BankName, &va.BankCode, &va.Status,
	)
	if err != nil {
		return VirtualAccountRecord{}, fmt.Errorf("insert virtual account: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return VirtualAccountRecord{}, err
	}
	return va, nil
}
