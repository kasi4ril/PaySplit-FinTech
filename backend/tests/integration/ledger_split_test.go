package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
)

func TestEndToEnd_LedgerSplitConcurrencyAndWalletReversal(t *testing.T) {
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
		AuthService:        authSvc,
		AuthHandler:        handlers.NewAuthHandler(authSvc, authRepo, false),
		KycHandler:         handlers.NewKycHandler(kycSvc, kycRepo),
		DestinationHandler: handlers.NewDestinationHandler(destSvc, destRepo),
		SplitHandler:       handlers.NewSplitHandler(orchestrator, ledgerRepo, kycRepo, destRepo, stubPay),
		AdminHandler:       handlers.NewAdminHandler(pool, authRepo, kycRepo, orchestrator),
		KycRepo:            kycRepo,
	})

	// 1. Seed an ADMIN user and a verified CUSTOMER user
	adminReg, _ := authSvc.Register(ctx, service.RegisterInput{
		FirstName: "Root", LastName: "Admin", Email: "admin@paysplit.ng",
		Password: "AdminPassword123!", ConfirmPassword: "AdminPassword123!",
	}, "127.0.0.1")
	_, _ = pool.Exec(ctx, `UPDATE users SET role = 'ADMIN', email_verified_at = NOW() WHERE id = $1`, adminReg.UserID)
	adminToken, _, _ := authSvc.Login(ctx, "admin@paysplit.ng", "AdminPassword123!", "127.0.0.1")

	custReg, _ := authSvc.Register(ctx, service.RegisterInput{
		FirstName: "Tunde", LastName: "Bakare", Email: "tunde@example.com",
		Password: "Password123!", ConfirmPassword: "Password123!",
	}, "127.0.0.1")
	_ = authSvc.VerifyEmail(ctx, custReg.RawVerifyTokenDev, "127.0.0.1")
	_ = authSvc.CompleteProfileSetup(ctx, custReg.UserID, "NG", "+2348033445566", nil, "127.0.0.1")
	_, _, _ = kycSvc.SubmitNigeriaKyc(ctx, service.SubmitKycInput{
		UserID: custReg.UserID, IDType: "BVN", IDNumber: "22211133344", SelfieBase64: "selfie",
	}, "127.0.0.1")
	custToken, _, _ := authSvc.Login(ctx, "tunde@example.com", "Password123!", "127.0.0.1")

	// 2. Create Savings Wallet + Beneficiary + Active Rules (10% Tithe, 100k Mother, 200k Savings)
	wallet, _ := destSvc.CreateWallet(ctx, service.CreateWalletInput{
		UserID: custReg.UserID, Name: "Emergency Fund", Category: "EMERGENCY",
	})
	ben, _ := destSvc.CreateBeneficiary(ctx, service.CreateBeneficiaryInput{
		UserID: custReg.UserID, Name: "Mother", Category: "FAMILY",
		BankCode: "058", BankName: "GTBank", AccountNumber: "0112233445",
	})

	_, _ = destSvc.CreateSplitRule(ctx, service.CreateSplitRuleInput{
		UserID: custReg.UserID, Name: "Tithe 10%", DestinationType: "BENEFICIARY",
		DestinationID: ben.ID, AllocationType: "PERCENTAGE", AllocationValue: 1000, Priority: 1, Activate: true,
	}, "127.0.0.1")
	_, _ = destSvc.CreateSplitRule(ctx, service.CreateSplitRuleInput{
		UserID: custReg.UserID, Name: "Save 200k", DestinationType: "WALLET",
		DestinationID: wallet.ID, AllocationType: "FIXED", AllocationValue: 200_000_00, Priority: 2, Activate: true,
	}, "127.0.0.1")

	// 3. Admin triggers a ₦600,000.00 (60,000,000 kobo) salary pay-in
	payInBody, _ := json.Marshal(map[string]any{
		"user_id":     custReg.UserID,
		"amount_kobo": 60_000_000,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/pay-ins", bytes.NewReader(payInBody))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin pay-in, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify 60k + 200k = 260k allocated, 340k remaining
	var execOut postgres.SplitExecutionRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &execOut)
	if execOut.AllocatedKobo != 26_000_000 || execOut.RemainingKobo != 34_000_000 {
		t.Fatalf("unexpected split totals: allocated=%d remaining=%d", execOut.AllocatedKobo, execOut.RemainingKobo)
	}

	// 4. Move ₦50,000 (5,000,000 kobo) from Savings Wallet back to Salary Account (FR-11)
	moveBody := `{"amount_kobo":5000000,"idempotency_key":"w2s_test_1"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/wallets/"+wallet.ID+"/move-to-salary", bytes.NewBufferString(moveBody))
	req.Header.Set("Authorization", "Bearer "+custToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on move-to-salary, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Concurrency test: fire 5 simultaneous Manual "Run Now" requests against remaining ₦390,000
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := httptest.NewRequest(http.MethodPost, "/api/v1/splits/run", nil)
			r.Header.Set("Authorization", "Bearer "+custToken)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			codes[idx] = w.Code
		}(i)
	}
	wg.Wait()

	// 6. Verify strict zero-sum double-entry ledger invariant across the entire database
	var netLedgerSum int64
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN direction = 'DEBIT' THEN -amount_kobo ELSE amount_kobo END), 0)
		FROM ledger_lines
	`).Scan(&netLedgerSum)
	if err != nil {
		t.Fatalf("ledger sum query failed: %v", err)
	}
	if netLedgerSum != 0 {
		t.Fatalf("CRITICAL LEDGER VIOLATION: debits != credits, net diff = %d kobo", netLedgerSum)
	}
}
