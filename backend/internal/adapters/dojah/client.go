package dojah

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

type Config struct {
	BaseURL       string
	AppID         string
	PrivateKey    string
	WebhookSecret string
}

type Adapter struct {
	cfg        Config
	httpClient *http.Client
}

func NewAdapter(cfg Config) *Adapter {
	return &Adapter{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (a *Adapter) StartKyc(ctx context.Context, req ports.KycRequest) (ports.KycResult, error) {
	// 1. Validate identity (BVN or NIN) + selfie liveness via Dojah KYC endpoint
	endpoint := fmt.Sprintf("%s/api/v1/kyc/bvn/verify", a.cfg.BaseURL)
	payload := map[string]any{
		"bvn":          req.IDNumber,
		"selfie_image": req.SelfieBase64,
		"first_name":   req.FirstName,
		"last_name":    req.LastName,
	}
	if req.IDType == "NIN" {
		endpoint = fmt.Sprintf("%s/api/v1/kyc/nin/verify", a.cfg.BaseURL)
		payload = map[string]any{
			"nin":          req.IDNumber,
			"selfie_image": req.SelfieBase64,
			"first_name":   req.FirstName,
			"last_name":    req.LastName,
		}
	}

	raw, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return ports.KycResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("AppId", a.cfg.AppID)
	httpReq.Header.Set("Authorization", a.cfg.PrivateKey)

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return ports.KycResult{}, fmt.Errorf("dojah request failed: %w", err)
	}
	defer resp.Body.Close()

	var parsed struct {
		Entity struct {
			ReferenceID   string `json:"reference_id"`
			Status        string `json:"status"`
			LivenessCheck bool   `json:"liveness_check"`
			Message       string `json:"message"`
		} `json:"entity"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return ports.KycResult{}, fmt.Errorf("dojah decode failed: %w", err)
	}

	status := ports.KycPendingReview
	if resp.StatusCode >= 200 && resp.StatusCode < 300 && parsed.Entity.LivenessCheck {
		status = ports.KycApproved
	} else if resp.StatusCode >= 400 {
		status = ports.KycRejected
	}

	ref := parsed.Entity.ReferenceID
	if ref == "" {
		ref = fmt.Sprintf("dojah_%s_%d", req.UserID, time.Now().Unix())
	}

	return ports.KycResult{
		Provider:       "DOJAH",
		ProviderRef:    ref,
		Status:         status,
		LivenessPassed: parsed.Entity.LivenessCheck,
		Reason:         parsed.Entity.Message,
	}, nil
}

func (a *Adapter) GetStatus(ctx context.Context, providerRef string) (ports.KycResult, error) {
	return ports.KycResult{
		Provider:    "DOJAH",
		ProviderRef: providerRef,
		Status:      ports.KycPendingReview,
	}, nil
}

func (a *Adapter) VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool {
	if a.cfg.WebhookSecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(a.cfg.WebhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

func (a *Adapter) ParseWebhook(rawBody []byte) (string, ports.KycResult, error) {
	var evt struct {
		EventID     string `json:"event_id"`
		ReferenceID string `json:"reference_id"`
		Status      string `json:"verification_status"`
		Liveness    bool   `json:"liveness_passed"`
		Reason      string `json:"reason"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return "", ports.KycResult{}, err
	}

	norm := ports.KycPendingReview
	switch evt.Status {
	case "approved", "verified":
		if evt.Liveness {
			norm = ports.KycApproved
		} else {
			norm = ports.KycActionRequired
		}
	case "rejected", "failed":
		norm = ports.KycRejected
	}

	return evt.EventID, ports.KycResult{
		Provider:       "DOJAH",
		ProviderRef:    evt.ReferenceID,
		Status:         norm,
		LivenessPassed: evt.Liveness,
		Reason:         evt.Reason,
	}, nil
}
