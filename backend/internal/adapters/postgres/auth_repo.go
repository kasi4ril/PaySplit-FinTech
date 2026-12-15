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
)

var (
	ErrDuplicateEmail = errors.New("email address is already registered")
	ErrNotFound       = errors.New("record not found")
	ErrInvalidToken   = errors.New("verification token is invalid or expired")
)

type UserRecord struct {
	ID                string
	Email             string
	PasswordHash      string
	Role              string
	Status            string
	FirstName         string
	LastName          string
	CountryCode       *string
	PhoneE164         *string
	EmailVerifiedAt   *time.Time
	ExpectedSalaryDay *int16
	CreatedAt         time.Time
}

type AuthRepository struct {
	pool *pgxpool.Pool
}

func NewAuthRepository(pool *pgxpool.Pool) *AuthRepository {
	return &AuthRepository{pool: pool}
}

func (r *AuthRepository) CreateUserWithToken(
	ctx context.Context,
	email, passwordHash, firstName, lastName, tokenHash string,
	expiresAt time.Time,
) (UserRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return UserRecord{}, err
	}
	defer tx.Rollback(ctx)

	var u UserRecord
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, role, first_name, last_name)
		VALUES ($1, $2, 'CUSTOMER', $3, $4)
		RETURNING id, email, password_hash, role, status, first_name, last_name, email_verified_at, created_at
	`, email, passwordHash, firstName, lastName).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &u.FirstName, &u.LastName, &u.EmailVerifiedAt, &u.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return UserRecord{}, ErrDuplicateEmail
		}
		return UserRecord{}, fmt.Errorf("insert user: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, u.ID, tokenHash, expiresAt)
	if err != nil {
		return UserRecord{}, fmt.Errorf("insert verification token: %w", err)
	}

	// Initialize default NOT_STARTED KYC record so status queries are always deterministic
	_, err = tx.Exec(ctx, `
		INSERT INTO kyc_records (user_id, region, provider, status)
		VALUES ($1, 'NIGERIA', 'BYTID', 'NOT_STARTED')
	`, u.ID)
	if err != nil {
		return UserRecord{}, fmt.Errorf("init kyc record: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return UserRecord{}, err
	}
	return u, nil
}

func (r *AuthRepository) VerifyEmailByTokenHash(ctx context.Context, tokenHash string) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var tokenID, userID string
	err = tx.QueryRow(ctx, `
		SELECT id, user_id
		FROM email_verification_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW()
		FOR UPDATE
	`, tokenHash).Scan(&tokenID, &userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrInvalidToken
		}
		return "", err
	}

	if _, err := tx.Exec(ctx, `UPDATE email_verification_tokens SET used_at = NOW() WHERE id = $1`, tokenID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, NOW()), updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return userID, nil
}

func (r *AuthRepository) GetUserByEmail(ctx context.Context, email string) (UserRecord, error) {
	var u UserRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, role, status, first_name, last_name, country_code, phone_e164, email_verified_at, expected_salary_day, created_at
		FROM users
		WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &u.FirstName, &u.LastName,
		&u.CountryCode, &u.PhoneE164, &u.EmailVerifiedAt, &u.ExpectedSalaryDay, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserRecord{}, ErrNotFound
		}
		return UserRecord{}, err
	}
	return u, nil
}

func (r *AuthRepository) GetUserByID(ctx context.Context, userID string) (UserRecord, error) {
	var u UserRecord
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, role, status, first_name, last_name, country_code, phone_e164, email_verified_at, expected_salary_day, created_at
		FROM users
		WHERE id = $1
	`, userID).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.Status, &u.FirstName, &u.LastName,
		&u.CountryCode, &u.PhoneE164, &u.EmailVerifiedAt, &u.ExpectedSalaryDay, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserRecord{}, ErrNotFound
		}
		return UserRecord{}, err
	}
	return u, nil
}

// UpdateUserStatus changes a customer's administrative standing. Administrator
// accounts are intentionally not eligible for suspension.
func (r *AuthRepository) UpdateUserStatus(ctx context.Context, userID, status string) (UserRecord, error) {
	var u UserRecord
	err := r.pool.QueryRow(ctx, `
		UPDATE users
		SET status = $2, updated_at = NOW()
		WHERE id = $1 AND role = 'CUSTOMER'
		RETURNING id, email, role, status, first_name, last_name, email_verified_at, expected_salary_day, created_at
	`, userID, status).Scan(
		&u.ID, &u.Email, &u.Role, &u.Status, &u.FirstName, &u.LastName,
		&u.EmailVerifiedAt, &u.ExpectedSalaryDay, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserRecord{}, ErrNotFound
		}
		return UserRecord{}, err
	}
	return u, nil
}

func (r *AuthRepository) UpdateProfileSetup(ctx context.Context, userID, countryCode, phoneE164 string, expectedSalaryDay *int16) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users
		SET country_code = $2,
		    phone_e164 = $3,
		    expected_salary_day = COALESCE($4, expected_salary_day),
		    updated_at = NOW()
		WHERE id = $1
	`, userID, countryCode, phoneE164, expectedSalaryDay)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AuthRepository) WriteAuditLog(ctx context.Context, actorID *string, actorRole, action, resourceType, resourceID, ip string, meta map[string]any) error {
	rawMeta, _ := json.Marshal(meta)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO audit_logs (actor_id, actor_role, action, resource_type, resource_id, ip_address, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, actorID, actorRole, action, resourceType, resourceID, ip, rawMeta)
	return err
}
