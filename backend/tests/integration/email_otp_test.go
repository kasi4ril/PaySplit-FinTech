package integration_test

import (
	"context"
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
)

func setupOTPTestDB(t *testing.T) (*pgxpool.Pool, *postgres.AuthRepository, *service.AuthService, *recordingMailer) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5435/paysplit_test?sslmode=disable"
	}
	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if err := postgres.RunMigrations(ctx, pool, "../../migrations"); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	repo := postgres.NewAuthRepository(pool)
	mailer := &recordingMailer{}
	svc := service.NewAuthService(repo, mailer, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	return pool, repo, svc, mailer
}

func registerTestUser(t *testing.T, svc *service.AuthService, email string) service.RegisterOutput {
	t.Helper()
	out, err := svc.Register(context.Background(), service.RegisterInput{
		FirstName:       "Ada",
		LastName:        "Obi",
		Email:           email,
		Password:        "StrongPass123!",
		ConfirmPassword: "StrongPass123!",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	return out
}

func TestEmailOTP_VerificationIsSingleUse(t *testing.T) {
	_, _, svc, _ := setupOTPTestDB(t)
	ctx := context.Background()

	reg := registerTestUser(t, svc, "otp-basic@example.com")
	if !regexp.MustCompile(`^\d{6}$`).MatchString(reg.RawOTPDev) {
		t.Fatalf("expected 6-digit dev OTP, got %q", reg.RawOTPDev)
	}
	if reg.AccessToken == "" {
		t.Fatal("expected an access token from registration")
	}

	// A wrong code must not verify.
	if err := svc.VerifyEmailWithOTP(ctx, "otp-basic@example.com", "000000", "127.0.0.1"); !errors.Is(err, postgres.ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP for wrong code, got %v", err)
	}

	// The correct code verifies.
	if err := svc.VerifyEmailWithOTP(ctx, "otp-basic@example.com", reg.RawOTPDev, "127.0.0.1"); err != nil {
		t.Fatalf("expected verification success, got %v", err)
	}

	// Replaying the same code must fail: codes are single-use.
	if err := svc.VerifyEmailWithOTP(ctx, "otp-basic@example.com", reg.RawOTPDev, "127.0.0.1"); !errors.Is(err, postgres.ErrInvalidOTP) {
		t.Fatalf("expected replay to fail with ErrInvalidOTP, got %v", err)
	}

	_, user, err := svc.Login(ctx, "otp-basic@example.com", "StrongPass123!", "127.0.0.1")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if user.EmailVerifiedAt == nil {
		t.Fatal("expected email_verified_at to be set after OTP verification")
	}
}

func TestEmailOTP_ExhaustedAttemptsBurnTheCode(t *testing.T) {
	_, _, svc, _ := setupOTPTestDB(t)
	ctx := context.Background()

	reg := registerTestUser(t, svc, "otp-brute@example.com")

	var lastErr error
	for i := 0; i < 6; i++ {
		code := "999999"
		if code == reg.RawOTPDev {
			code = "999998"
		}
		lastErr = svc.VerifyEmailWithOTP(ctx, "otp-brute@example.com", code, "127.0.0.1")
	}
	if !errors.Is(lastErr, postgres.ErrOTPTooManyAttempts) && !errors.Is(lastErr, postgres.ErrInvalidOTP) {
		t.Fatalf("expected the code to be burned after repeated failures, got %v", lastErr)
	}

	// The correct code must now fail too, because the record was consumed.
	if err := svc.VerifyEmailWithOTP(ctx, "otp-brute@example.com", reg.RawOTPDev, "127.0.0.1"); !errors.Is(err, postgres.ErrInvalidOTP) {
		t.Fatalf("expected burned code to reject the correct value, got %v", err)
	}
}

func TestEmailOTP_ResendCooldownAndInvalidation(t *testing.T) {
	pool, _, svc, _ := setupOTPTestDB(t)
	ctx := context.Background()

	reg := registerTestUser(t, svc, "otp-resend@example.com")

	// Immediate resend is refused by the cooldown.
	if _, err := svc.ResendEmailOTP(ctx, "otp-resend@example.com", "127.0.0.1"); !errors.Is(err, postgres.ErrOTPRateLimited) {
		t.Fatalf("expected ErrOTPRateLimited, got %v", err)
	}

	// Move the last send outside the cooldown window, then resend.
	if _, err := pool.Exec(ctx, `
		UPDATE email_otps SET created_at = NOW() - INTERVAL '2 minutes'
		WHERE user_id = (SELECT id FROM users WHERE email = $1)
	`, "otp-resend@example.com"); err != nil {
		t.Fatalf("backdate otp: %v", err)
	}

	newCode, err := svc.ResendEmailOTP(ctx, "otp-resend@example.com", "127.0.0.1")
	if err != nil {
		t.Fatalf("expected resend to succeed after cooldown, got %v", err)
	}
	if newCode == "" {
		t.Fatal("expected resend to return the newly issued code")
	}

	// The previous code must no longer work.
	if err := svc.VerifyEmailWithOTP(ctx, "otp-resend@example.com", reg.RawOTPDev, "127.0.0.1"); !errors.Is(err, postgres.ErrInvalidOTP) {
		t.Fatalf("expected old code to be invalidated, got %v", err)
	}
	if err := svc.VerifyEmailWithOTP(ctx, "otp-resend@example.com", newCode, "127.0.0.1"); err != nil {
		t.Fatalf("expected new code to verify, got %v", err)
	}
}

func TestEmailOTP_UnknownAddressDoesNotLeak(t *testing.T) {
	_, _, svc, _ := setupOTPTestDB(t)

	// Unknown addresses get the same quiet success as known ones.
	if err := svc.VerifyEmailWithOTP(context.Background(), "nobody@example.com", "123456", "127.0.0.1"); !errors.Is(err, postgres.ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP for unknown address, got %v", err)
	}
	if _, err := svc.ResendEmailOTP(context.Background(), "nobody@example.com", "127.0.0.1"); err != nil {
		t.Fatalf("expected silent success for unknown address, got %v", err)
	}
}

func TestEmailOTP_IsDeliveredByEmailAndVerifies(t *testing.T) {
	_, _, svc, mailer := setupOTPTestDB(t)
	ctx := context.Background()

	reg := registerTestUser(t, svc, "otp-email@example.com")
	if reg.EmailError != "" {
		t.Fatalf("expected verification email to send, got %q", reg.EmailError)
	}
	if mailer.count() != 1 {
		t.Fatalf("expected one verification email, got %d", mailer.count())
	}
	msg := mailer.last()
	if msg.ToEmail != "otp-email@example.com" {
		t.Fatalf("email sent to %q", msg.ToEmail)
	}
	if !regexp.MustCompile(reg.RawOTPDev).MatchString(msg.HTML) {
		t.Fatalf("verification email body does not contain the OTP")
	}
	if err := svc.VerifyEmailWithOTP(ctx, "otp-email@example.com", reg.RawOTPDev, "127.0.0.1"); err != nil {
		t.Fatalf("OTP from the email did not verify: %v", err)
	}
}

type failingMailer struct{}

func (failingMailer) Send(_ context.Context, _ ports.EmailMessage) error {
	return errors.New("provider rejected the request")
}

func TestEmailOTP_SendFailureIsReported(t *testing.T) {
	pool, repo, _, _ := setupOTPTestDB(t)
	svc := service.NewAuthService(repo, failingMailer{}, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	ctx := context.Background()

	// Registration itself must still succeed so the account exists and the user
	// can retry delivery, but the failure must be visible on the output.
	out, err := svc.Register(ctx, service.RegisterInput{
		FirstName: "Ada", LastName: "Obi", Email: "otp-fail@example.com",
		Password: "StrongPass123!", ConfirmPassword: "StrongPass123!",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("registration should not fail on mail error: %v", err)
	}
	if out.EmailError == "" {
		t.Fatal("expected EmailError to report the provider failure")
	}

	// Resend must surface the mail failure to the caller.
	if _, err := pool.Exec(ctx, `
		UPDATE email_otps SET created_at = NOW() - INTERVAL '2 minutes'
		WHERE user_id = (SELECT id FROM users WHERE email = $1)
	`, "otp-fail@example.com"); err != nil {
		t.Fatalf("backdate otp: %v", err)
	}
	if _, err := svc.ResendEmailOTP(ctx, "otp-fail@example.com", "127.0.0.1"); !errors.Is(err, service.ErrMailerUnavailable) {
		t.Fatalf("expected ErrMailerUnavailable from resend, got %v", err)
	}
}
