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
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
)

type stubVerificationProvider struct{}

func (s *stubVerificationProvider) StartKyc(ctx context.Context, req ports.KycRequest) (ports.KycResult, error) {
	return ports.KycResult{
		Provider:       "DOJAH_SANDBOX",
		ProviderRef:    "ref_kyc_" + req.UserID[:8],
		Status:         ports.KycApproved,
		LivenessPassed: true,
	}, nil
}
func (s *stubVerificationProvider) GetStatus(ctx context.Context, providerRef string) (ports.KycResult, error) {
	return ports.KycResult{Provider: "DOJAH_SANDBOX", ProviderRef: providerRef, Status: ports.KycApproved, LivenessPassed: true}, nil
}
func (s *stubVerificationProvider) VerifyWebhookSignature(sig string, body []byte) bool { return true }
func (s *stubVerificationProvider) ParseWebhook(body []byte) (string, ports.KycResult, error) {
	return "", ports.KycResult{}, nil
}

type stubPaymentProvider struct{}

func (s *stubPaymentProvider) ProvisionVirtualAccount(ctx context.Context, req ports.VirtualAccountRequest) (ports.VirtualAccountDetails, error) {
	return ports.VirtualAccountDetails{
		Provider:           "HEPAID_SANDBOX",
		ProviderAccountRef: "va_" + req.UserID[:8],
		AccountNumber:      "9088776655",
		AccountName:        "PaySplit - " + req.FirstName + " " + req.LastName,
		BankName:           "Wema Bank",
		BankCode:           "035",
	}, nil
}
func (s *stubPaymentProvider) LookupBankAccount(ctx context.Context, bankCode, acct string) (ports.AccountLookupResult, error) {
	return ports.AccountLookupResult{AccountNumber: acct, AccountName: "Mama Khatang", BankCode: bankCode}, nil
}
func (s *stubPaymentProvider) InitiateTransfer(ctx context.Context, req ports.PayoutRequest) (ports.PayoutResult, error) {
	return ports.PayoutResult{ProviderRef: "trf_123", Status: ports.TransferSuccess}, nil
}
func (s *stubPaymentProvider) VerifyTransferStatus(ctx context.Context, key string) (ports.PayoutResult, error) {
	return ports.PayoutResult{ProviderRef: "trf_123", Status: ports.TransferSuccess}, nil
}
func (s *stubPaymentProvider) VerifyWebhookSignature(sig string, body []byte) bool { return true }
func (s *stubPaymentProvider) Name() string                                        { return "STUB" }
func (s *stubPaymentProvider) WebhookSignatureHeader() string                      { return "X-Stub-Signature" }
func (s *stubPaymentProvider) ParsePayInWebhook(body []byte) (ports.IncomingPayInEvent, error) {
	return ports.IncomingPayInEvent{}, nil
}

func TestKycGatingAndVirtualAccountProvisioning(t *testing.T) {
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
	ledgerRepo := postgres.NewLedgerSplitRepository(pool)

	stubPay := &stubPaymentProvider{}
	stubVer := &stubVerificationProvider{}

	authSvc := service.NewAuthService(authRepo, nil, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	kycSvc := service.NewKycService(authRepo, kycRepo, stubVer, stubPay, nil, "test-aes-256-encryption-key-32bytes!")
	destSvc := service.NewDestinationService(destRepo, kycRepo, authRepo, stubPay, "test-aes-256-encryption-key-32bytes!")
	orchestrator := service.NewSplitOrchestrator(ledgerRepo, kycRepo, destRepo, destSvc, authRepo, stubPay, nil)

	router := httptransport.NewRouter(httptransport.RouterDeps{
		AuthService:  authSvc,
		AuthHandler:  handlers.NewAuthHandler(authSvc, authRepo, false),
		KycHandler:   handlers.NewKycHandler(kycSvc, kycRepo),
		SplitHandler: handlers.NewSplitHandler(orchestrator, ledgerRepo, kycRepo, destRepo, stubPay),
		KycRepo:      kycRepo,
	})

	// 1. Register, verify email, complete profile setup
	reg, _ := authSvc.Register(ctx, service.RegisterInput{
		FirstName: "Chidi", LastName: "Eze", Email: "chidi@example.com",
		Password: "Password123!", ConfirmPassword: "Password123!",
	}, "127.0.0.1")
	_ = authSvc.VerifyEmail(ctx, reg.RawVerifyTokenDev, "127.0.0.1")
	_ = authSvc.CompleteProfileSetup(ctx, reg.UserID, "NG", "+2348011223344", nil, "127.0.0.1")
	jwtToken, _, _ := authSvc.Login(ctx, "chidi@example.com", "Password123!", "127.0.0.1")

	// 2. Unverified user must be blocked from restricted financial endpoints (FR-06)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/splits/run", nil)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 KYC_REQUIRED before verification, got %d", rec.Code)
	}

	// 3. Submit BVN + Liveness -> Approves KYC and provisions virtual salary account
	kycPayload := `{"id_type":"BVN","id_number":"22233344455","selfie_base64":"data:image/jpeg;base64,/9j/4AAQ..."}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/kyc/nigeria", bytes.NewBufferString(kycPayload))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on kyc submit, got %d: %s", rec.Code, rec.Body.String())
	}

	var kycResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &kycResp)
	kycObj := kycResp["kyc"].(map[string]any)
	if kycObj["id_masked"] != "222*****455" {
		t.Errorf("expected masked BVN 222*****455, got %v", kycObj["id_masked"])
	}

	// 4. Restricted financial endpoint is now past the KYC gate (returns 422 NO_AVAILABLE_FUNDS instead of 403)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/splits/run", nil)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 NO_AVAILABLE_FUNDS past KYC gate, got %d", rec.Code)
	}

	// 5. GET /api/v1/salary-account returns the dedicated virtual account
	req = httptest.NewRequest(http.MethodGet, "/api/v1/salary-account", nil)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /salary-account, got %d", rec.Code)
	}
}
