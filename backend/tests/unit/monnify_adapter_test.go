package unit_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/monnify"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

// newFakeMonnify serves the auth endpoint plus one canned API response and
// records the authenticated request for contract assertions.
func newFakeMonnify(t *testing.T, respBody string) (*monnify.Adapter, *map[string]any, *string) {
	t.Helper()
	captured := map[string]any{}
	path := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/auth/login" {
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") {
				t.Errorf("auth login must use Basic auth, got %q", r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(`{"requestSuccessful":true,"responseMessage":"success","responseBody":{"accessToken":"tok_123","expiresIn":3600}}`))
			return
		}
		path = r.URL.Path
		if got := r.Header.Get("Authorization"); got != "Bearer tok_123" {
			t.Errorf("unexpected auth header %q", got)
		}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &captured)
		}
		_, _ = w.Write([]byte(respBody))
	}))
	t.Cleanup(srv.Close)

	adapter := monnify.NewAdapter(monnify.Config{
		APIKey:        "api_key",
		SecretKey:     "secret_key",
		ContractCode:  "1234567890",
		BaseURL:       srv.URL,
		WalletAccount: "9999999999",
		WebhookSecret: "whsec_test",
	})
	return adapter, &captured, &path
}

func TestMonnify_ProvisionReservedAccount(t *testing.T) {
	body := `{"requestSuccessful":true,"responseMessage":"success","responseBody":{
		"accountReference":"PS-user_1","accountName":"Ada Obi",
		"accounts":[
			{"bankCode":"058","bankName":"GTBank","accountNumber":"1111111111","accountName":"PAYSPLIT/ADA OBI"},
			{"bankCode":"035","bankName":"Wema Bank","accountNumber":"2222222222","accountName":"PAYSPLIT/ADA OBI"}
		]}}`
	adapter, captured, path := newFakeMonnify(t, body)

	got, err := adapter.ProvisionVirtualAccount(context.Background(), ports.VirtualAccountRequest{
		UserID: "user_1", FirstName: "Ada", LastName: "Obi",
		Email: "ada@example.com", Phone: "+2348012345678", BVN: "22211133344",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *path != "/api/v2/bank-transfer/reserved-accounts" {
		t.Fatalf("unexpected path %s", *path)
	}
	if (*captured)["accountReference"] != "PS-user_1" || (*captured)["customerBvn"] != "22211133344" {
		t.Fatalf("unexpected request body: %v", *captured)
	}
	if (*captured)["contractCode"] != "1234567890" {
		t.Fatalf("contract code not sent: %v", (*captured)["contractCode"])
	}
	// Wema is preferred when the provider returns several banks.
	if got.Provider != "MONNIFY" || got.AccountNumber != "2222222222" || got.BankCode != "035" {
		t.Fatalf("unexpected provisioned account: %+v", got)
	}
	if got.ProviderAccountRef != "PS-user_1" {
		t.Fatalf("unexpected provider ref %q", got.ProviderAccountRef)
	}
}

func TestMonnify_ProvisionRequiresBVN(t *testing.T) {
	adapter := monnify.NewAdapter(monnify.Config{APIKey: "k", SecretKey: "s", ContractCode: "c"})
	if _, err := adapter.ProvisionVirtualAccount(context.Background(), ports.VirtualAccountRequest{UserID: "u"}); err == nil {
		t.Fatal("expected an error when BVN is missing")
	}
}

func TestMonnify_LookupBankAccount(t *testing.T) {
	body := `{"requestSuccessful":true,"responseMessage":"success","responseBody":{
		"accountNumber":"0123456789","accountName":"ADEBAYO JOSEPH","bankCode":"058"}}`
	adapter, captured, _ := newFakeMonnify(t, body)

	got, err := adapter.LookupBankAccount(context.Background(), "058", "0123456789")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if (*captured)["accountNumber"] != "0123456789" || (*captured)["bankCode"] != "058" {
		t.Fatalf("unexpected request body: %v", *captured)
	}
	if got.AccountName != "ADEBAYO JOSEPH" {
		t.Fatalf("unexpected account name %q", got.AccountName)
	}
}

func TestMonnify_InitiateTransferUsesNairaAndWallet(t *testing.T) {
	body := `{"requestSuccessful":true,"responseMessage":"success","responseBody":{
		"reference":"payout_1","status":"SUCCESS"}}`
	adapter, captured, path := newFakeMonnify(t, body)

	res, err := adapter.InitiateTransfer(context.Background(), ports.PayoutRequest{
		IdempotencyKey: "payout_1", AmountKobo: 500000, Currency: "NGN",
		BankCode: "058", AccountNumber: "0123456789", AccountName: "ADEBAYO JOSEPH",
		Narration: "PaySplit allocation",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *path != "/api/v2/disbursements/single" {
		t.Fatalf("unexpected path %s", *path)
	}
	// Monnify expects Naira, not kobo.
	if (*captured)["amount"] != float64(5000) {
		t.Fatalf("expected amount 5000, got %v", (*captured)["amount"])
	}
	if (*captured)["sourceAccountNumber"] != "9999999999" {
		t.Fatalf("expected disbursement wallet to be the source, got %v", (*captured)["sourceAccountNumber"])
	}
	if res.Status != ports.TransferSuccess || res.ProviderRef != "payout_1" {
		t.Fatalf("unexpected payout result: %+v", res)
	}
}

func TestMonnify_WebhookSignatureAndPayInParsing(t *testing.T) {
	adapter := monnify.NewAdapter(monnify.Config{APIKey: "k", SecretKey: "s", ContractCode: "c", WebhookSecret: "whsec_test"})
	body := []byte(`{
		"eventType":"SUCCESSFUL_TRANSACTION",
		"eventData":{
			"transactionReference":"MNFY|2026|0001",
			"paymentReference":"MNFY|2026|pay",
			"amountPaid":"25000.50",
			"currency":"NGN",
			"paymentStatus":"PAID",
			"product":{"reference":"PS-user_1","type":"RESERVED_ACCOUNT"},
			"accountDetails":{"accountNumber":"2222222222"}
		}}`)

	mac := hmac.New(sha512.New, []byte("whsec_test"))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	if !adapter.VerifyWebhookSignature(sig, body) {
		t.Fatal("expected a valid HMAC-SHA512 signature to pass")
	}
	if adapter.VerifyWebhookSignature("deadbeef", body) {
		t.Fatal("expected an invalid signature to fail")
	}

	evt, err := adapter.ParsePayInWebhook(body)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if evt.ProviderEventID != "MNFY|2026|0001" || evt.ProviderAccountRef != "PS-user_1" {
		t.Fatalf("unexpected parsed event: %+v", evt)
	}
	if evt.AmountKobo != 2500050 {
		t.Fatalf("expected Naira to be converted to kobo, got %d", evt.AmountKobo)
	}
	if evt.Currency != "NGN" || evt.AccountNumber != "2222222222" {
		t.Fatalf("unexpected parsed event: %+v", evt)
	}
}

func TestMonnify_IgnoresNonCollectionEvents(t *testing.T) {
	adapter := monnify.NewAdapter(monnify.Config{APIKey: "k", SecretKey: "s", ContractCode: "c", WebhookSecret: "w"})
	body := []byte(`{"eventType":"SUCCESSFUL_DISBURSEMENT","eventData":{"amountPaid":"100.00"}}`)
	if _, err := adapter.ParsePayInWebhook(body); err != ports.ErrIgnoredWebhook {
		t.Fatalf("expected ErrIgnoredWebhook, got %v", err)
	}
}

func TestMonnify_ErrorsWhenUnconfigured(t *testing.T) {
	adapter := monnify.NewAdapter(monnify.Config{})
	if _, err := adapter.LookupBankAccount(context.Background(), "058", "0123456789"); err == nil {
		t.Fatal("expected an error when Monnify is unconfigured")
	}
	if adapter.VerifyWebhookSignature("anything", []byte("{}")) {
		t.Fatal("an unconfigured webhook secret must never verify")
	}
}
