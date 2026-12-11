package integration_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

func setupTestDB(t *testing.T) *postgres.AuthRepository {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/paysplit_test?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Skipf("skipping integration test (database unavailable at %s): %v", dbURL, err)
	}
	t.Cleanup(pool.Close)

	// Reset schema cleanly for isolated test run
	_, err = pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
	if err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if err := postgres.RunMigrationFile(ctx, pool, "../../migrations/001_init.sql"); err != nil {
		t.Fatalf("run migration: %v", err)
	}

	return postgres.NewAuthRepository(pool)
}

func TestAuthFlow_RegistrationVerificationAndRBAC(t *testing.T) {
	repo := setupTestDB(t)
	authSvc := service.NewAuthService(repo, nil, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	ctx := context.Background()

	// 1. Register new customer
	regOut, err := authSvc.Register(ctx, service.RegisterInput{
		FirstName:       "Shwarji",
		LastName:        "Khatang",
		Email:           "shwarji@example.com",
		Password:        "StrongPass123!",
		ConfirmPassword: "StrongPass123!",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	// 2. Duplicate registration must return ErrDuplicateEmail
	_, err = authSvc.Register(ctx, service.RegisterInput{
		FirstName:       "Shwarji",
		LastName:        "Khatang",
		Email:           "shwarji@example.com",
		Password:        "StrongPass123!",
		ConfirmPassword: "StrongPass123!",
	}, "127.0.0.1")
	if !errors.Is(err, postgres.ErrDuplicateEmail) {
		t.Fatalf("expected ErrDuplicateEmail, got %v", err)
	}

	// 3. Profile setup before email verification must be rejected (FR-01)
	err = authSvc.CompleteProfileSetup(ctx, regOut.UserID, "NG", "+2348012345678", "127.0.0.1")
	if !errors.Is(err, service.ErrEmailNotVerified) {
		t.Fatalf("expected ErrEmailNotVerified, got %v", err)
	}

	// 4. Verify email using token
	if err := authSvc.VerifyEmail(ctx, regOut.RawVerifyTokenDev, "127.0.0.1"); err != nil {
		t.Fatalf("verify email failed: %v", err)
	}

	// 5. Profile setup now succeeds
	if err := authSvc.CompleteProfileSetup(ctx, regOut.UserID, "NG", "+2348012345678", "127.0.0.1"); err != nil {
		t.Fatalf("profile setup after verification failed: %v", err)
	}

	// 6. Customer JWT must be blocked from Admin routes (FR-29)
	jwtToken, _, err := authSvc.Login(ctx, "shwarji@example.com", "StrongPass123!", "127.0.0.1")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	adminHandler := middleware.Authenticate(authSvc)(
		middleware.RequireRole("ADMIN")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec := httptest.NewRecorder()
	adminHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for customer accessing admin route, got %d", rec.Code)
	}
}
