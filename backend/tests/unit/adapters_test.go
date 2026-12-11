package unit_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/hepaid"
)

func TestHePaidAdapter_WebhookSignatureAndParsing(t *testing.T) {
	secret := "test_webhook_secret_123"
	adapter := hepaid.NewAdapter(hepaid.Config{
		BaseURL:       "https://api.hepaid.tobee.dev",
		SecretKey:     "hp_test_dummy",
		WebhookSecret: secret,
	})

	payload := []byte(`{
		"event_id": "evt_998877",
		"event": "virtual_account.credit",
		"data": {
			"account_reference": "va_ref_001",
			"account_number": "9012345678",
			"amount_kobo": 60000000,
			"currency": "NGN",
			"reference": "tx_sal_dec_2026"
		}
	}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	validSig := hex.EncodeToString(mac.Sum(nil))

	if !adapter.VerifyWebhookSignature(validSig, payload) {
		t.Fatal("expected valid HMAC signature to pass")
	}
	if adapter.VerifyWebhookSignature("tampered_sig", payload) {
		t.Fatal("expected tampered HMAC signature to fail")
	}

	evt, err := adapter.ParsePayInWebhook(payload)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if evt.AmountKobo != 60000000 || evt.ProviderEventID != "evt_998877" {
		t.Errorf("unexpected parsed event: %+v", evt)
	}
}
