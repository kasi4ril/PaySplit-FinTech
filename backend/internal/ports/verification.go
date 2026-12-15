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
	// LivenessSessionID is the id of a previously passed, hosted liveness
	// session. When set it takes precedence over SelfieBase64 because the
	// vendor has already attested that a live person was present.
	LivenessSessionID string
}

type KycResult struct {
	Provider       string
	ProviderRef    string
	Status         NormalizedKycStatus
	LivenessPassed bool
	Reason         string
}

// VerificationProvider isolates regional KYC + liveness vendors (Bytid, Prembly, Smile ID).
type VerificationProvider interface {
	StartKyc(ctx context.Context, req KycRequest) (KycResult, error)
	GetStatus(ctx context.Context, providerRef string) (KycResult, error)
	VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool
	ParseWebhook(rawBody []byte) (eventID string, result KycResult, err error)
}

// LivenessSession describes a hosted liveness session that the client opens to
// prove a live human is present. Status is one of pending, passed, failed or
// expired.
type LivenessSession struct {
	ID     string
	Status string
	URL    string
}

// LivenessProvider is implemented by vendors that offer a hosted liveness step.
// Kept separate from VerificationProvider so an identity-only vendor still
// satisfies the base contract.
type LivenessProvider interface {
	CreateLivenessSession(ctx context.Context, reference, redirectURL string) (LivenessSession, error)
	GetLivenessSession(ctx context.Context, id string) (LivenessSession, error)
}
