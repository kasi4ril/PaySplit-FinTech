package unit_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/bytid"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

func decodeJSON(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	out := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
	}
	return out
}

// newFakeBytid serves a canned identity response and records the request body
// so tests can assert what was actually sent to the vendor.
func newFakeBytid(t *testing.T, respBody string) (*bytid.Adapter, *map[string]any, *string) {
	t.Helper()
	captured := map[string]any{}
	path := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if got := r.Header.Get("Authorization"); got != "Bearer uvk_test_key" {
			t.Errorf("unexpected auth header %q", got)
		}
		captured = decodeJSON(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(respBody))
	}))
	t.Cleanup(srv.Close)

	adapter := bytid.NewAdapter(bytid.Config{APIKey: "uvk_test_key", BaseURL: srv.URL, WebhookSecret: "whsec_test"})
	return adapter, &captured, &path
}

func TestBytidAdapter_ApprovesVerifiedIdentityWithLiveness(t *testing.T) {
	body := `{"success":true,"data":{"id":"id_1","reference":"ref_abc","status":"verified",
		"face_match":{"status":"matched","score":96,"liveness":"passed"}},"request_id":"req_1"}`
	adapter, captured, path := newFakeBytid(t, body)

	res, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "user_1", IDType: "BVN", IDNumber: "22211133344",
		FirstName: "Ada", LastName: "Obi", SelfieBase64: "data:image/jpeg;base64,AAAA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *path != "/identity/bvn/face-match" {
		t.Fatalf("expected BVN face-match path, got %s", *path)
	}
	if (*captured)["selfie_image"] != "AAAA" {
		t.Fatalf("expected data-URI prefix stripped, got %v", (*captured)["selfie_image"])
	}
	if res.Status != ports.KycApproved || !res.LivenessPassed {
		t.Fatalf("expected APPROVED with liveness, got %s/%v", res.Status, res.LivenessPassed)
	}
	if res.ProviderRef != "ref_abc" {
		t.Fatalf("expected provider reference to be preserved, got %q", res.ProviderRef)
	}
}

func TestBytidAdapter_NINUsesNINEndpoint(t *testing.T) {
	body := `{"success":true,"data":{"reference":"ref_nin","status":"verified",
		"face_match":{"status":"matched","score":90,"liveness":"passed"}}}`
	adapter, _, path := newFakeBytid(t, body)

	_, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "user_2", IDType: "NIN", IDNumber: "12345678901", SelfieBase64: "AAAA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *path != "/identity/nin/face-match" {
		t.Fatalf("expected NIN face-match path, got %s", *path)
	}
}

func TestBytidAdapter_RejectsFaceMismatch(t *testing.T) {
	body := `{"success":true,"data":{"reference":"ref_x","status":"verified",
		"face_match":{"status":"not_matched","score":12,"liveness":"passed"}}}`
	adapter, _, _ := newFakeBytid(t, body)

	res, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "u", IDType: "BVN", IDNumber: "22211133344", SelfieBase64: "AAAA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != ports.KycRejected {
		t.Fatalf("expected REJECTED for face mismatch, got %s", res.Status)
	}
}

func TestBytidAdapter_HoldsLowScoresForReview(t *testing.T) {
	body := `{"success":true,"data":{"reference":"ref_x","status":"verified",
		"face_match":{"status":"matched","score":55,"liveness":"passed"}}}`
	adapter, _, _ := newFakeBytid(t, body)

	res, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "u", IDType: "BVN", IDNumber: "22211133344", SelfieBase64: "AAAA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != ports.KycPendingReview {
		t.Fatalf("expected PENDING_REVIEW below the score threshold, got %s", res.Status)
	}
}

func TestBytidAdapter_DoesNotApproveWithoutLiveness(t *testing.T) {
	// A static photo can match a face but cannot prove a live person. If the
	// vendor did not check liveness, approval would be unsafe.
	body := `{"success":true,"data":{"reference":"ref_x","status":"verified",
		"face_match":{"status":"matched","score":97,"liveness":"not_checked"}}}`
	adapter, _, _ := newFakeBytid(t, body)

	res, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "u", IDType: "BVN", IDNumber: "22211133344", SelfieBase64: "AAAA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != ports.KycPendingReview || res.LivenessPassed {
		t.Fatalf("expected PENDING_REVIEW without liveness, got %s/%v", res.Status, res.LivenessPassed)
	}
}

func TestBytidAdapter_RejectsUnknownIdentity(t *testing.T) {
	body := `{"success":true,"data":{"reference":"ref_x","status":"not_found","message":"no record"}}`
	adapter, _, _ := newFakeBytid(t, body)

	res, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "u", IDType: "BVN", IDNumber: "22211133344", SelfieBase64: "AAAA",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != ports.KycRejected {
		t.Fatalf("expected REJECTED for unknown identity, got %s", res.Status)
	}
}

func TestBytidAdapter_RequiresSelfieOrSession(t *testing.T) {
	adapter := bytid.NewAdapter(bytid.Config{APIKey: "uvk_test_key"})
	res, err := adapter.StartKyc(context.Background(), ports.KycRequest{
		UserID: "u", IDType: "BVN", IDNumber: "22211133344",
	})
	if err != nil {
		t.Fatalf("expected a result, not an error: %v", err)
	}
	if res.Status != ports.KycActionRequired {
		t.Fatalf("expected ACTION_REQUIRED without selfie/session, got %s", res.Status)
	}
}

func TestBytidAdapter_ErrorsWhenUnconfigured(t *testing.T) {
	adapter := bytid.NewAdapter(bytid.Config{})
	if _, err := adapter.StartKyc(context.Background(), ports.KycRequest{IDType: "BVN", IDNumber: "1", SelfieBase64: "A"}); err == nil {
		t.Fatal("expected an error when no API key is configured")
	}
}

func TestBytidAdapter_WebhookSignature(t *testing.T) {
	secret := "whsec_test"
	adapter := bytid.NewAdapter(bytid.Config{APIKey: "k", WebhookSecret: secret})
	body := []byte(`{"id":"evt_1","type":"liveness.completed","data":{"reference":"ref_1","status":"passed","live":true}}`)

	sign := func(ts int64) string {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(fmt.Sprintf("%d.", ts)))
		mac.Write(body)
		return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
	}

	now := time.Now().Unix()
	if !adapter.VerifyWebhookSignature(sign(now), body) {
		t.Fatal("expected a fresh, correctly signed payload to verify")
	}
	if adapter.VerifyWebhookSignature(sign(now-600), body) {
		t.Fatal("expected a six-minute-old signature to be rejected")
	}
	if adapter.VerifyWebhookSignature(sign(now), []byte(`tampered`)) {
		t.Fatal("expected a tampered body to be rejected")
	}

	eventID, res, err := adapter.ParseWebhook(body)
	if err != nil {
		t.Fatalf("parse webhook: %v", err)
	}
	if eventID != "evt_1" || res.Status != ports.KycApproved || !res.LivenessPassed {
		t.Fatalf("unexpected parsed webhook: id=%s status=%s live=%v", eventID, res.Status, res.LivenessPassed)
	}
}

func TestBytidAdapter_WebhookRejectedWithoutSecret(t *testing.T) {
	adapter := bytid.NewAdapter(bytid.Config{APIKey: "k"})
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	if adapter.VerifyWebhookSignature("t="+ts+",v1=deadbeef", []byte("{}")) {
		t.Fatal("an unconfigured webhook secret must never verify")
	}
}

func TestBytidAdapter_UsesUniqueReferencePerAttempt(t *testing.T) {
	body := `{"success":true,"data":{"reference":"ref_x","status":"verified",
		"face_match":{"status":"matched","score":90,"liveness":"passed"}}}`
	adapter, captured, _ := newFakeBytid(t, body)

	req := ports.KycRequest{UserID: "user_1", IDType: "BVN", IDNumber: "22211133344", SelfieBase64: "AAAA"}
	if _, err := adapter.StartKyc(context.Background(), req); err != nil {
		t.Fatalf("first attempt: %v", err)
	}
	first, _ := (*captured)["reference"].(string)
	if _, err := adapter.StartKyc(context.Background(), req); err != nil {
		t.Fatalf("second attempt: %v", err)
	}
	second, _ := (*captured)["reference"].(string)

	if first == "" || second == "" {
		t.Fatal("reference was not sent")
	}
	if first == "user_1" || second == "user_1" {
		t.Fatal("reference must not be the bare user id; Bytid rejects reused references")
	}
	if first == second {
		t.Fatalf("two attempts reused the same reference %q", first)
	}
}
