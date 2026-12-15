package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
)

// paymentsStub lets tests deliver a canned pay-in webhook and provision a
// deterministic collection account.
type paymentsStub struct {
	evt ports.IncomingPayInEvent
}

func (p *paymentsStub) ProvisionVirtualAccount(_ context.Context, req ports.VirtualAccountRequest) (ports.VirtualAccountDetails, error) {
	return ports.VirtualAccountDetails{
		Provider:           "STUB",
		ProviderAccountRef: "PS-" + req.UserID,
		AccountNumber:      "9999999999",
		AccountName:        "PAYSPLIT / TEST",
		BankName:           "Wema Bank",
		BankCode:           "035",
	}, nil
}

func (p *paymentsStub) LookupBankAccount(_ context.Context, bankCode, acct string) (ports.AccountLookupResult, error) {
	return ports.AccountLookupResult{AccountNumber: acct, AccountName: "TEST ACCOUNT", BankCode: bankCode}, nil
}

func (p *paymentsStub) InitiateTransfer(_ context.Context, req ports.PayoutRequest) (ports.PayoutResult, error) {
	return ports.PayoutResult{ProviderRef: req.IdempotencyKey, Status: ports.TransferSuccess}, nil
}

func (p *paymentsStub) VerifyTransferStatus(_ context.Context, key string) (ports.PayoutResult, error) {
	return ports.PayoutResult{ProviderRef: key, Status: ports.TransferSuccess}, nil
}

func (p *paymentsStub) VerifyWebhookSignature(_ string, _ []byte) bool { return true }
func (p *paymentsStub) ParsePayInWebhook(_ []byte) (ports.IncomingPayInEvent, error) {
	return p.evt, nil
}
func (p *paymentsStub) Name() string                   { return "STUB" }
func (p *paymentsStub) WebhookSignatureHeader() string { return "X-Stub-Signature" }

type adminSuite struct {
	pool         *pgxpool.Pool
	authRepo     *postgres.AuthRepository
	kycRepo      *postgres.KycBankingRepository
	destRepo     *postgres.DestinationRepository
	ledgerRepo   *postgres.LedgerSplitRepository
	authSvc      *service.AuthService
	kycSvc       *service.KycService
	destSvc      *service.DestinationService
	orchestrator *service.SplitOrchestrator
	payments     *paymentsStub
	mailer       ports.EmailSender
	router       http.Handler
}

func setupAdminSuite(t *testing.T) *adminSuite {
	t.Helper()
	return setupAdminSuiteWithMailer(t, nil)
}

func setupAdminSuiteWithMailer(t *testing.T, mailer ports.EmailSender) *adminSuite {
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

	authRepo := postgres.NewAuthRepository(pool)
	kycRepo := postgres.NewKycBankingRepository(pool)
	destRepo := postgres.NewDestinationRepository(pool)
	ledgerRepo := postgres.NewLedgerSplitRepository(pool)

	const secret = "test-aes-256-encryption-key-32bytes!"
	payments := &paymentsStub{}
	verifier := &stubVerificationProvider{}

	authSvc := service.NewAuthService(authRepo, mailer, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	kycSvc := service.NewKycService(authRepo, kycRepo, verifier, payments, mailer, secret)
	destSvc := service.NewDestinationService(destRepo, kycRepo, authRepo, payments, secret)
	orchestrator := service.NewSplitOrchestrator(ledgerRepo, kycRepo, destRepo, destSvc, authRepo, payments, mailer)

	router := httptransport.NewRouter(httptransport.RouterDeps{
		AuthService:  authSvc,
		AuthHandler:  handlers.NewAuthHandler(authSvc, authRepo, false),
		KycHandler:   handlers.NewKycHandler(kycSvc, kycRepo),
		SplitHandler: handlers.NewSplitHandler(orchestrator, ledgerRepo, kycRepo, destRepo, payments),
		AdminHandler: handlers.NewAdminHandler(pool, authRepo, kycRepo, orchestrator),
		KycRepo:      kycRepo,
	})

	return &adminSuite{
		pool: pool, authRepo: authRepo, kycRepo: kycRepo,
		destRepo: destRepo, ledgerRepo: ledgerRepo,
		authSvc: authSvc, kycSvc: kycSvc, destSvc: destSvc, orchestrator: orchestrator,
		payments: payments, mailer: mailer, router: router,
	}
}

// createVerifiedCustomer registers a customer and walks them through email
// verification and profile setup, returning the user id and a session token.
func (s *adminSuite) createVerifiedCustomer(t *testing.T, email string) (string, string) {
	t.Helper()
	ctx := context.Background()
	reg, err := s.authSvc.Register(ctx, service.RegisterInput{
		FirstName: "Chidi", LastName: "Eze", Email: email,
		Password: "Password123!", ConfirmPassword: "Password123!",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("register %s: %v", email, err)
	}
	if err := s.authSvc.VerifyEmail(ctx, reg.RawVerifyTokenDev, "127.0.0.1"); err != nil {
		t.Fatalf("verify email: %v", err)
	}
	if err := s.authSvc.CompleteProfileSetup(ctx, reg.UserID, "NG", "+2348011223344", nil, "127.0.0.1"); err != nil {
		t.Fatalf("profile setup: %v", err)
	}
	token, _, err := s.authSvc.Login(ctx, email, "Password123!", "127.0.0.1")
	if err != nil {
		t.Fatalf("login %s: %v", email, err)
	}
	return reg.UserID, token
}

func (s *adminSuite) approveKyc(t *testing.T, userID string) {
	t.Helper()
	if _, _, err := s.kycSvc.SubmitNigeriaKyc(context.Background(), service.SubmitKycInput{
		UserID: userID, IDType: "BVN", IDNumber: "22233344455", SelfieBase64: "/9j/4AAQ",
	}, "127.0.0.1"); err != nil {
		t.Fatalf("submit kyc: %v", err)
	}
}

func TestAdmin_UserDetailAndSuspension(t *testing.T) {
	s := setupAdminSuite(t)
	ctx := context.Background()

	customerID, customerToken := s.createVerifiedCustomer(t, "customer@example.com")
	s.approveKyc(t, customerID)

	// Promote the second account to ADMIN and log in with the new role.
	adminID, _ := s.createVerifiedCustomer(t, "admin@example.com")
	if _, err := s.pool.Exec(ctx, `UPDATE users SET role = 'ADMIN' WHERE id = $1`, adminID); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	adminToken, _, err := s.authSvc.Login(ctx, "admin@example.com", "Password123!", "127.0.0.1")
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	// Customers cannot reach admin routes.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users/"+customerID, nil)
	req.Header.Set("Authorization", "Bearer "+customerToken)
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for customer on admin route, got %d", rec.Code)
	}

	// Admin detail includes profile, KYC and the provisioned salary account.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/users/"+customerID, nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin user detail, got %d: %s", rec.Code, rec.Body.String())
	}
	var detail map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if detail["kyc_status"] != "APPROVED" {
		t.Fatalf("expected APPROVED kyc, got %v", detail["kyc_status"])
	}
	user, _ := detail["user"].(map[string]any)
	if user == nil || user["status"] != "ACTIVE" || user["email_verified"] != true {
		t.Fatalf("unexpected user block: %v", detail["user"])
	}
	if detail["virtual_account"] == nil {
		t.Fatal("expected a provisioned virtual account")
	}
	if _, ok := detail["wallets"]; !ok {
		t.Fatal("expected wallets field")
	}
	if _, ok := detail["split_rules"]; !ok {
		t.Fatal("expected split_rules field")
	}

	// Suspend the customer; login must then be refused.
	patch := func(status string) int {
		body, _ := json.Marshal(map[string]string{"status": status, "reason": "test"})
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+customerID+"/status", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		s.router.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := patch("SUSPENDED"); code != http.StatusOK {
		t.Fatalf("expected 200 suspending user, got %d", code)
	}
	if _, _, err := s.authSvc.Login(ctx, "customer@example.com", "Password123!", "127.0.0.1"); err != service.ErrAccountSuspended {
		t.Fatalf("expected suspended login to be refused, got %v", err)
	}

	if code := patch("ACTIVE"); code != http.StatusOK {
		t.Fatalf("expected 200 reactivating user, got %d", code)
	}
	if _, _, err := s.authSvc.Login(ctx, "customer@example.com", "Password123!", "127.0.0.1"); err != nil {
		t.Fatalf("expected reactivated login to succeed, got %v", err)
	}

	if code := patch("FROZEN"); code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for an invalid status, got %d", code)
	}
}

func TestPayInWebhook_CreditsSalaryAndStartsSplit(t *testing.T) {
	s := setupAdminSuite(t)
	ctx := context.Background()

	customerID, _ := s.createVerifiedCustomer(t, "paid@example.com")
	s.approveKyc(t, customerID)

	var providerRef string
	if err := s.pool.QueryRow(ctx, `SELECT provider_account_ref FROM virtual_accounts WHERE user_id = $1`, customerID).Scan(&providerRef); err != nil {
		t.Fatalf("load virtual account ref: %v", err)
	}

	s.payments.evt = ports.IncomingPayInEvent{
		ProviderEventID:    "evt_payin_1",
		ProviderAccountRef: providerRef,
		AccountNumber:      "9999999999",
		AmountKobo:         500000,
		Currency:           "NGN",
		ProviderTxRef:      "TX-1",
	}

	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/monnify", bytes.NewBufferString(`{}`))
		req.Header.Set("X-Stub-Signature", "valid")
		rec := httptest.NewRecorder()
		s.router.ServeHTTP(rec, req)
		return rec
	}

	rec := post()
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on pay-in webhook, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["status"] != "accepted" {
		t.Fatalf("expected accepted pay-in, got %v", body)
	}

	var balance int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN ll.direction = 'CREDIT' THEN ll.amount_kobo ELSE -ll.amount_kobo END), 0)
		FROM ledger_lines ll
		JOIN ledger_accounts la ON la.id = ll.ledger_account_id
		WHERE la.user_id = $1 AND la.account_type = 'SALARY_COLLECTION'
	`, customerID).Scan(&balance); err != nil {
		t.Fatalf("read salary balance: %v", err)
	}
	if balance != 500000 {
		t.Fatalf("expected 500000 kobo credited, got %d", balance)
	}

	var executions int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM split_executions WHERE user_id = $1`, customerID).Scan(&executions); err != nil {
		t.Fatalf("count split executions: %v", err)
	}
	if executions != 1 {
		t.Fatalf("expected the pay-in to create one split execution, got %d", executions)
	}

	// A redelivery must not double-credit.
	rec = post()
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on duplicate webhook, got %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["status"] != "already_processed" {
		t.Fatalf("expected duplicate to be ignored, got %v", body)
	}
	var after int64
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN ll.direction = 'CREDIT' THEN ll.amount_kobo ELSE -ll.amount_kobo END), 0)
		FROM ledger_lines ll
		JOIN ledger_accounts la ON la.id = ll.ledger_account_id
		WHERE la.user_id = $1 AND la.account_type = 'SALARY_COLLECTION'
	`, customerID).Scan(&after)
	if after != balance {
		t.Fatalf("duplicate webhook changed the balance: %d -> %d", balance, after)
	}
}
