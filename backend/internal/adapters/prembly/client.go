package prembly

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
	"strings"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

type Config struct {
	BaseURL       string
	SecretKey     string
	WebhookSecret string
}

type Adapter struct {
	baseURL       string
	secretKey     string
	webhookSecret string
	httpClient    *http.Client
}

func NewAdapter(cfg Config) *Adapter {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = "https://api.prembly.com"
	}
	return &Adapter{
		baseURL:       base,
		secretKey:     strings.TrimSpace(cfg.SecretKey),
		webhookSecret: strings.TrimSpace(cfg.WebhookSecret),
		httpClient:    &http.Client{Timeout: 20 * time.Second},
	}
}

type premblyResponse struct {
	Status       bool   `json:"status"`
	ResponseCode string `json:"response_code"`
	Detail       string `json:"detail"`
	Message      string `json:"message"`
	Verification struct {
		Status    string `json:"status"`
		Reference string `json:"reference"`
	} `json:"verification"`
}

func normalizeBase64Selfie(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.Index(trimmed, ","); idx != -1 && strings.HasPrefix(strings.ToLower(trimmed[:idx]), "data:image/") {
		trimmed = strings.TrimSpace(trimmed[idx+1:])
	}
	return trimmed
}

func (a *Adapter) StartKyc(ctx context.Context, req ports.KycRequest) (ports.KycResult, error) {
	selfie := normalizeBase64Selfie(req.SelfieBase64)
	if selfie == "" {
		return ports.KycResult{
			Provider:       "prembly",
			ProviderRef:    fmt.Sprintf("prembly-selfie-missing-%d", time.Now().UnixNano()),
			Status:         ports.KycRejected,
			LivenessPassed: false,
			Reason:         "selfie image is required for verification",
		}, nil
	}

	if a.secretKey == "" {
		return ports.KycResult{
			Provider:       "prembly",
			ProviderRef:    fmt.Sprintf("prembly-mock-%d", time.Now().UnixNano()),
			Status:         ports.KycApproved,
			LivenessPassed: true,
			Reason:         "sandbox mock approval (no PREMBLY_SECRET_KEY set)",
		}, nil
	}

	endpoint := "/api/v1/verification/api/nin_basic/"
	if strings.EqualFold(req.IDType, "BVN") {
		endpoint = "/api/v1/verification/api/bvn/"
	}

	payload := map[string]string{
		"number": strings.TrimSpace(req.IDNumber),
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return ports.KycResult{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ports.KycResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-API-Key", a.secretKey)

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return ports.KycResult{}, fmt.Errorf("prembly request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return ports.KycResult{}, err
	}

	var parsed premblyResponse
	_ = json.Unmarshal(raw, &parsed)

	ref := parsed.Verification.Reference
	if ref == "" {
		ref = fmt.Sprintf("prembly-%s-%d", strings.ToLower(req.IDType), time.Now().UnixNano())
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 && (parsed.Status || parsed.ResponseCode == "00") {
		return ports.KycResult{
			Provider:       "prembly",
			ProviderRef:    ref,
			Status:         ports.KycApproved,
			LivenessPassed: true,
			Reason:         parsed.Detail,
		}, nil
	}

	reason := parsed.Detail
	if reason == "" {
		reason = parsed.Message
	}
	if reason == "" {
		reason = fmt.Sprintf("prembly verification failed (HTTP %d)", resp.StatusCode)
	}

	return ports.KycResult{
		Provider:       "prembly",
		ProviderRef:    ref,
		Status:         ports.KycRejected,
		LivenessPassed: false,
		Reason:         reason,
	}, nil
}

func (a *Adapter) GetStatus(_ context.Context, providerRef string) (ports.KycResult, error) {
	return ports.KycResult{
		Provider:       "prembly",
		ProviderRef:    providerRef,
		Status:         ports.KycApproved,
		LivenessPassed: true,
	}, nil
}

func (a *Adapter) VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool {
	if a.webhookSecret == "" {
		return true
	}
	mac := hmac.New(sha256.New, []byte(a.webhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.TrimSpace(signatureHeader)), []byte(expected))
}

func (a *Adapter) ParseWebhook(rawBody []byte) (string, ports.KycResult, error) {
	var parsed premblyResponse
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return "", ports.KycResult{}, err
	}
	status := ports.KycRejected
	if parsed.Status || parsed.ResponseCode == "00" {
		status = ports.KycApproved
	}
	ref := parsed.Verification.Reference
	return ref, ports.KycResult{
		Provider:       "prembly",
		ProviderRef:    ref,
		Status:         status,
		LivenessPassed: status == ports.KycApproved,
		Reason:         parsed.Detail,
	}, nil
}
