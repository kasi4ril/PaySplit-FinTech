package ports

import "context"

type NormalizedKycStatus string

const (
	KycNotStarted     NormalizedKycStatus = "NOT_STARTED"
	KycInProgress     NormalizedKycStatus = "IN_PROGRESS"
	KycPendingReview  NormalizedKycStatus = "PENDING_REVIEW"
	KycActionRequired NormalizedKycStatus = "ACTION_REQUIRED"
	KycApproved       NormalizedKycStatus = "APPROVED"
	KycRejected       NormalizedKycStatus = "REJECTED"
)

type KycRequest struct {
	UserID       string
	Region       string // e.g. "NIGERIA"
	IDType       string // "BVN" or "NIN"
	IDNumber     string // Raw 11-digit BVN/NIN (never logged)
	FirstName    string
	LastName     string
	SelfieBase64 string // Base64 live capture for liveness check
}

type KycResult struct {
	Provider       string
	ProviderRef    string
	Status         NormalizedKycStatus
	LivenessPassed bool
	Reason         string
}

// VerificationProvider isolates regional KYC + liveness vendors (Dojah, Smile ID, Persona).
type VerificationProvider interface {
	StartKyc(ctx context.Context, req KycRequest) (KycResult, error)
	GetStatus(ctx context.Context, providerRef string) (KycResult, error)
	VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool
	ParseWebhook(rawBody []byte) (eventID string, result KycResult, err error)
}
