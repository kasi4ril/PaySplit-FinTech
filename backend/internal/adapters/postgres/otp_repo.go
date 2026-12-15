package postgres

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidOTP        = errors.New("verification code is invalid or has expired")
	ErrOTPTooManyAttempts = errors.New("too many incorrect attempts; request a new code")
	ErrOTPRateLimited    = errors.New("please wait before requesting another code")
)

// OTPPurpose values mirror the CHECK constraint on email_otps.purpose.
const (
	OTPPurposeEmailVerification = "EMAIL_VERIFICATION"
	OTPPurposePasswordReset     = "PASSWORD_RESET"
	OTPPurposeLogin             = "LOGIN"
)

// CreateEmailOTP invalidates any outstanding codes for the same purpose and
// stores a fresh one. Codes are single-use: only the newest can succeed.
func (r *AuthRepository) CreateEmailOTP(ctx context.Context, userID, otpHash, purpose string, expiresAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE email_otps
		SET consumed_at = NOW()
		WHERE user_id = $1 AND purpose = $2 AND consumed_at IS NULL
	`, userID, purpose); err != nil {
		return fmt.Errorf("invalidate prior otps: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO email_otps (user_id, otp_hash, purpose, expires_at)
		VALUES ($1, $2, $3, $4)
	`, userID, otpHash, purpose, expiresAt); err != nil {
		return fmt.Errorf("insert otp: %w", err)
	}

	return tx.Commit(ctx)
}

// LastOTPRequestedAt reports when a code was last issued for the purpose. Used
// to enforce a resend cooldown (0 time means never).
func (r *AuthRepository) LastOTPRequestedAt(ctx context.Context, userID, purpose string) (time.Time, error) {
	var last time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT created_at
		FROM email_otps
		WHERE user_id = $1 AND purpose = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, userID, purpose).Scan(&last)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	return last, nil
}

// ReplaceVerificationToken swaps the emailed deep-link token, invalidating any
// previously issued links for the user.
func (r *AuthRepository) ReplaceVerificationToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE email_verification_tokens
		SET used_at = NOW()
		WHERE user_id = $1 AND used_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("invalidate prior tokens: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, userID, tokenHash, expiresAt); err != nil {
		return fmt.Errorf("insert verification token: %w", err)
	}

	return tx.Commit(ctx)
}

// ConsumeEmailOTP validates a submitted code in one transaction. Attempts are
// counted on every submission; once the budget is exhausted the code is burned
// so an attacker cannot keep guessing. A correct submission marks the email as
// verified on the user record.
func (r *AuthRepository) ConsumeEmailOTP(ctx context.Context, userID, otpHash, purpose string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		otpID       string
		storedHash  string
		attempts    int
		maxAttempts int
		expiresAt   time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT id, otp_hash, attempts, max_attempts, expires_at
		FROM email_otps
		WHERE user_id = $1 AND purpose = $2 AND consumed_at IS NULL
		ORDER BY created_at DESC
		LIMIT 1
		FOR UPDATE
	`, userID, purpose).Scan(&otpID, &storedHash, &attempts, &maxAttempts, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidOTP
		}
		return err
	}

	if time.Now().After(expiresAt) || attempts >= maxAttempts {
		if _, burnErr := tx.Exec(ctx, `UPDATE email_otps SET consumed_at = NOW() WHERE id = $1`, otpID); burnErr != nil {
			return burnErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return commitErr
		}
		if attempts >= maxAttempts {
			return ErrOTPTooManyAttempts
		}
		return ErrInvalidOTP
	}

	// Count the attempt before deciding, so a crash mid-check cannot grant free tries.
	if _, err := tx.Exec(ctx, `UPDATE email_otps SET attempts = attempts + 1 WHERE id = $1`, otpID); err != nil {
		return err
	}

	if subtle.ConstantTimeCompare([]byte(storedHash), []byte(otpHash)) != 1 {
		remaining := maxAttempts - (attempts + 1)
		if remaining <= 0 {
			if _, err := tx.Exec(ctx, `UPDATE email_otps SET consumed_at = NOW() WHERE id = $1`, otpID); err != nil {
				return err
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
			return ErrOTPTooManyAttempts
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return ErrInvalidOTP
	}

	if _, err := tx.Exec(ctx, `UPDATE email_otps SET consumed_at = NOW() WHERE id = $1`, otpID); err != nil {
		return err
	}

	if purpose == OTPPurposeEmailVerification {
		if _, err := tx.Exec(ctx, `
			UPDATE users
			SET email_verified_at = COALESCE(email_verified_at, NOW()), updated_at = NOW()
			WHERE id = $1
		`, userID); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
