package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
)

func TestDestinationsAndSplitRules_ConstraintsAndKycGating(t *testing.T) {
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

	_, _ = pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`)
	if err := postgres.RunMigrations(ctx, pool, "../../migrations"); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	authRepo := postgres.NewAuthRepository(pool)
	kycRepo := postgres.NewKycBankingRepository(pool)
	destRepo := postgres.NewDestinationRepository(pool)

	stubPay := &stubPaymentProvider{}
	stubVer := &stubVerificationProvider{}

	authSvc := service.NewAuthService(authRepo, nil, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	kycSvc := service.NewKycService(authRepo, kycRepo, stubVer, stubPay, nil, "test-aes-256-encryption-key-32bytes!")
	destSvc := service.NewDestinationService(destRepo, kycRepo, authRepo, stubPay, "test-aes-256-encryption-key-32bytes!")

	router := httptransport.NewRouter(httptransport.RouterDeps{
		AuthService:        authSvc,
		AuthHandler:        handlers.NewAuthHandler(authSvc, authRepo, false),
		KycHandler:         handlers.NewKycHandler(kycSvc, kycRepo),
		DestinationHandler: handlers.NewDestinationHandler(destSvc, destRepo),
		KycRepo:            kycRepo,
	})

	// 1. Register + verify email + profile setup (KYC still NOT_STARTED)
	reg, _ := authSvc.Register(ctx, service.RegisterInput{
		FirstName: "Amina", LastName: "Bello", Email: "amina@example.com",
		Password: "Password123!", ConfirmPassword: "Password123!",
	}, "127.0.0.1")
	_ = authSvc.VerifyEmail(ctx, reg.RawVerifyTokenDev, "127.0.0.1")
	_ = authSvc.CompleteProfileSetup(ctx, reg.UserID, "NG", "+2348022334455", nil, "127.0.0.1")
	jwtToken, _, _ := authSvc.Login(ctx, "amina@example.com", "Password123!", "127.0.0.1")

	// 2. Pre-KYC user creates a Savings Wallet
	walletBody := `{"name":"House Rent","category":"RENT","target_kobo":120000000}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallets", bytes.NewBufferString(walletBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating wallet, got %d: %s", rec.Code, rec.Body.String())
	}
	var walletResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &walletResp)
	walletID := walletResp["id"].(string)

	// 3. Pre-KYC user creates a Beneficiary (account number must be masked in response)
	benBody := `{"name":"Mama","category":"FAMILY","bank_code":"058","bank_name":"GTBank","account_number":"0123456789"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/beneficiaries", bytes.NewBufferString(benBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating beneficiary, got %d: %s", rec.Code, rec.Body.String())
	}
	var benResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &benResp)
	if benResp["account_number_masked"] != "******6789" {
		t.Errorf("expected masked account ******6789, got %v", benResp["account_number_masked"])
	}

	// 4. Pre-KYC user trying to create an ACTIVE split rule is rejected with 403 KYC_REQUIRED
	activeRuleBody := `{"name":"Rent Split","destination_type":"WALLET","destination_id":"` + walletID + `","allocation_type":"FIXED","allocation_value":10000000,"priority":1,"activate":true}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/split-rules", bytes.NewBufferString(activeRuleBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 KYC_REQUIRED when activating rule pre-KYC, got %d", rec.Code)
	}

	// 5. Pre-KYC user creates a DRAFT split rule -> 201 Created
	draftRuleBody := `{"name":"Rent Split","destination_type":"WALLET","destination_id":"` + walletID + `","allocation_type":"FIXED","allocation_value":10000000,"priority":1,"activate":false}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/split-rules", bytes.NewBufferString(draftRuleBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating draft rule, got %d: %s", rec.Code, rec.Body.String())
	}
	var ruleResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &ruleResp)
	ruleID := ruleResp["id"].(string)

	// 6. Creating a second rule for the SAME wallet returns 409 Conflict
	req = httptest.NewRequest(http.MethodPost, "/api/v1/split-rules", bytes.NewBufferString(draftRuleBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 DUPLICATE_DESTINATION_RULE, got %d", rec.Code)
	}

	// 7. Complete KYC -> Activating the draft rule now succeeds (200 OK)
	_, _, _ = kycSvc.SubmitNigeriaKyc(ctx, service.SubmitKycInput{
		UserID: reg.UserID, IDType: "NIN", IDNumber: "70123456789", SelfieBase64: "base64selfie",
	}, "127.0.0.1")

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/split-rules/"+ruleID+"/status", bytes.NewBufferString(`{"status":"ACTIVE"}`))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 activating rule post-KYC, got %d: %s", rec.Code, rec.Body.String())
	}
}
