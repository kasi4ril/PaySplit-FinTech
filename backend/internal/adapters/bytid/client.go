package bytid

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

const defaultBaseURL = "https://api.bytid.com/v1"

// Compile-time guarantees: the service discovers hosted-liveness support by
// type-asserting the verifier to ports.LivenessProvider. If these signatures
// drift, the assertion silently fails and liveness returns 422 at runtime.
var (
	_ ports.VerificationProvider = (*Adapter)(nil)
	_ ports.LivenessProvider     = (*Adapter)(nil)
)

// FaceMatchThreshold is the score (0-100) at or above which a face comparison
// is treated as a match. Bytid also returns its own status; both must agree.
const FaceMatchThreshold = 80

type Config struct {
	APIKey        string
	BaseURL       string
	WebhookSecret string
}

type Adapter struct {
	apiKey        string
	baseURL       string
	webhookSecret string
	httpClient    *http.Client
}

func NewAdapter(cfg Config) *Adapter {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Adapter{
		apiKey:        strings.TrimSpace(cfg.APIKey),
		baseURL:       base,
		webhookSecret: strings.TrimSpace(cfg.WebhookSecret),
		httpClient:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (a *Adapter) Configured() bool { return a.apiKey != "" }

// verificationEnvelope is the documented shape for identity responses.
type verificationEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		ID         string `json:"id"`
		Reference  string `json:"reference"`
		Type       string `json:"type"`
		Status     string `json:"status"` // verified | not_found | failed
		Message    string `json:"message"`
		IDNumber   string `json:"id_number"`
		FieldMatch struct {
			FirstName   string `json:"first_name"`
			LastName    string `json:"last_name"`
			DateOfBirth string `json:"date_of_birth"`
		} `json:"field_matches"`
		FaceMatch *struct {
			Status   string `json:"status"` // matched | not_matched | unavailable
			Score    int    `json:"score"`
			Liveness string `json:"liveness"` // not_checked | passed
		} `json:"face_match"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	RequestID string `json:"request_id"`
}

// normalizeSelfie strips a data-URI prefix and whitespace if present.
func normalizeSelfie(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.Index(trimmed, ","); idx != -1 {
		prefix := strings.ToLower(trimmed[:idx])
		if strings.HasPrefix(prefix, "data:image/") {
			trimmed = strings.TrimSpace(trimmed[idx+1:])
		}
	}
	return trimmed
}

// StartKyc runs the combined identity + facial comparison. It prefers the
// passed liveness session when supplied (vendor-verified liveness) and falls
// back to the raw selfie frame otherwise.
func (a *Adapter) StartKyc(ctx context.Context, req ports.KycRequest) (ports.KycResult, error) {
	if !a.Configured() {
		return ports.KycResult{}, fmt.Errorf("bytid: API key is not configured")
	}

	idType := strings.ToUpper(strings.TrimSpace(req.IDType))
	var path string
	switch idType {
	case "BVN":
		path = "/identity/bvn/face-match"
	case "NIN":
		path = "/identity/nin/face-match"
	default:
		return ports.KycResult{}, fmt.Errorf("bytid: unsupported id type %q", req.IDType)
	}

	// Bytid requires a reference that has never been used before for any
	// verification or liveness session. The user id is stable across retries, so
	// derive a fresh reference per submission instead.
	reference := fmt.Sprintf("%s-kyc-%d", req.UserID, time.Now().UnixNano())
	payload := map[string]any{
		"id_number": strings.TrimSpace(req.IDNumber),
		"reference": reference,
	}
	if fn := strings.TrimSpace(req.FirstName); fn != "" {
		payload["first_name"] = fn
	}
	if ln := strings.TrimSpace(req.LastName); ln != "" {
		payload["last_name"] = ln
	}

	if sid := strings.TrimSpace(req.LivenessSessionID); sid != "" {
		payload["liveness_session_id"] = sid
	} else {
		selfie := normalizeSelfie(req.SelfieBase64)
		if selfie == "" {
			return ports.KycResult{
				Provider:    "BYTID",
				Status:      ports.KycActionRequired,
				Reason:      "a selfie image or liveness session is required for verification",
				ProviderRef: fmt.Sprintf("bytid-missing-selfie-%d", time.Now().UnixNano()),
			}, nil
		}
		payload["selfie_image"] = selfie
	}

	var env verificationEnvelope
	if err := a.doJSON(ctx, http.MethodPost, path, payload, &env); err != nil {
		return ports.KycResult{}, err
	}

	ref := env.Data.Reference
	if ref == "" {
		ref = env.Data.ID
	}
	if ref == "" {
		ref = fmt.Sprintf("bytid-%s-%d", strings.ToLower(idType), time.Now().UnixNano())
	}

	reason := env.Data.Message
	if reason == "" && env.Error != nil {
		reason = env.Error.Message
	}

	result := ports.KycResult{
		Provider:    "BYTID",
		ProviderRef: ref,
		Reason:      reason,
	}

	// Identity lookup failed outright.
	if !env.Success || env.Data.Status == "not_found" || env.Data.Status == "failed" {
		result.Status = ports.KycRejected
		if reason == "" {
			reason = "identity could not be verified"
			result.Reason = reason
		}
		return result, nil
	}

	if env.Data.FaceMatch == nil {
		// Identity verified but no facial comparison was returned. This is not
		// sufficient for disbursement; hold for review rather than approving.
		result.Status = ports.KycPendingReview
		return result, nil
	}

	switch env.Data.FaceMatch.Status {
	case "matched":
		if env.Data.FaceMatch.Score < FaceMatchThreshold {
			result.Status = ports.KycPendingReview
			result.Reason = fmt.Sprintf("face match score %d is below the %d threshold", env.Data.FaceMatch.Score, FaceMatchThreshold)
			return result, nil
		}
	case "not_matched":
		result.Status = ports.KycRejected
		result.Reason = "the selfie did not match the identity photo"
		return result, nil
	default: // unavailable
		result.Status = ports.KycPendingReview
		result.Reason = "face comparison was unavailable; manual review required"
		return result, nil
	}

	// Liveness is only trustworthy when the vendor checked it.
	if env.Data.FaceMatch.Liveness == "passed" {
		result.LivenessPassed = true
		result.Status = ports.KycApproved
		return result, nil
	}

	// Facial comparison succeeded but liveness was not established. Approving
	// here would let a photo of a photo through, so hold it for a human.
	result.Status = ports.KycPendingReview
	result.Reason = "facial match verified, but liveness was not confirmed"
	return result, nil
}

// livenessSession models the vendor's session object.
type livenessSession struct {
	Success bool `json:"success"`
	Data    struct {
		ID                 string   `json:"id"`
		Status             string   `json:"status"` // pending | passed | failed | expired
		Live               bool     `json:"live"`
		Score              *int     `json:"score"`
		Reasons            []string `json:"reasons"`
		UsableForFaceMatch bool     `json:"usable_for_face_match"`
		URL                string   `json:"url"`
		ExpiresAt          string   `json:"expires_at"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// CreateLivenessSession opens a hosted liveness session. The return type is the
// port's LivenessSession, not a local one: the service discovers hosted-liveness
// support by type-asserting to ports.LivenessProvider, which only succeeds when
// the method signatures match the interface exactly.
func (a *Adapter) CreateLivenessSession(ctx context.Context, reference, redirectURL string) (ports.LivenessSession, error) {
	if !a.Configured() {
		return ports.LivenessSession{}, fmt.Errorf("bytid: API key is not configured")
	}
	payload := map[string]any{"reference": reference}
	if redirectURL != "" {
		payload["redirect_url"] = redirectURL
	}
	var env livenessSession
	if err := a.doJSON(ctx, http.MethodPost, "/liveness/sessions", payload, &env); err != nil {
		return ports.LivenessSession{}, err
	}
	if !env.Success {
		return ports.LivenessSession{}, apiError(env.Error)
	}
	return ports.LivenessSession{ID: env.Data.ID, Status: env.Data.Status, URL: env.Data.URL}, nil
}

func (a *Adapter) GetLivenessSession(ctx context.Context, id string) (ports.LivenessSession, error) {
	if !a.Configured() {
		return ports.LivenessSession{}, fmt.Errorf("bytid: API key is not configured")
	}
	var env livenessSession
	if err := a.doJSON(ctx, http.MethodGet, "/liveness/sessions/"+strings.TrimSpace(id), nil, &env); err != nil {
		return ports.LivenessSession{}, err
	}
	if !env.Success {
		return ports.LivenessSession{}, apiError(env.Error)
	}
	return ports.LivenessSession{ID: env.Data.ID, Status: env.Data.Status, URL: env.Data.URL}, nil
}

// SimulateLivenessSession drives a sandbox session to a terminal state without
// the hosted UI. Only meaningful against sandbox keys.
func (a *Adapter) SimulateLivenessSession(ctx context.Context, id, outcome string) error {
	if !a.Configured() {
		return fmt.Errorf("bytid: API key is not configured")
	}
	payload := map[string]any{"outcome": outcome}
	var env struct {
		Success bool `json:"success"`
	}
	if err := a.doJSON(ctx, http.MethodPost, "/liveness/sessions/"+strings.TrimSpace(id)+"/simulate", payload, &env); err != nil {
		return err
	}
	if !env.Success {
		return fmt.Errorf("bytid: liveness simulation failed")
	}
	return nil
}

// GetStatus reports the stored outcome of a verification by reference.
func (a *Adapter) GetStatus(_ context.Context, providerRef string) (ports.KycResult, error) {
	return ports.KycResult{Provider: "BYTID", ProviderRef: providerRef, Status: ports.KycPendingReview}, nil
}

// VerifyWebhookSignature checks the documented `t=<ts>,v1=<hex>` scheme over
// "<t>.<raw body>". Timestamps older than five minutes are rejected.
func (a *Adapter) VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool {
	if a.webhookSecret == "" {
		return false
	}
	var ts, sig string
	for _, part := range strings.Split(signatureHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			ts = kv[1]
		case "v1":
			sig = kv[1]
		}
	}
	if ts == "" || sig == "" {
		return false
	}

	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	if time.Since(time.Unix(unix, 0)).Abs() > 5*time.Minute {
		return false
	}

	mac := hmac.New(sha256.New, []byte(a.webhookSecret))
	mac.Write([]byte(ts + "."))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(sig), []byte(expected))
}

func (a *Adapter) ParseWebhook(rawBody []byte) (string, ports.KycResult, error) {
	var evt struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Reference string   `json:"reference"`
			Status    string   `json:"status"`
			Live      bool     `json:"live"`
			Reasons   []string `json:"reasons"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return "", ports.KycResult{}, err
	}

	res := ports.KycResult{Provider: "BYTID", ProviderRef: evt.Data.Reference, Reason: strings.Join(evt.Data.Reasons, "; ")}
	switch evt.Data.Status {
	case "passed", "verified", "completed":
		res.Status = ports.KycApproved
		res.LivenessPassed = evt.Data.Live
	case "failed", "expired", "rejected":
		res.Status = ports.KycRejected
	default:
		res.Status = ports.KycPendingReview
	}
	return evt.ID, res, nil
}

func apiError(e *struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}) error {
	if e == nil {
		return fmt.Errorf("bytid: request failed")
	}
	return fmt.Errorf("bytid: %s: %s", e.Code, e.Message)
}

func (a *Adapter) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("bytid: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("bytid: read body: %w", err)
	}

	// Surface provider error envelopes even on non-2xx so callers get a reason.
	if out != nil {
		_ = json.Unmarshal(raw, out)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	var errEnv struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &errEnv) == nil && errEnv.Error != nil {
		return apiError(errEnv.Error)
	}
	return fmt.Errorf("bytid: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}
