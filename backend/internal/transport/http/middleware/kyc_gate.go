package middleware

import (
	"net/http"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
)

// RequireApprovedKyc blocks restricted financial execution endpoints until KYC is APPROVED.
func RequireApprovedKyc(kycRepo *postgres.KycBankingRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, _ := r.Context().Value(CtxUserID).(string)
			rec, err := kycRepo.GetKycByUserID(r.Context(), userID)
			if err != nil || rec.Status != "APPROVED" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"code":"KYC_REQUIRED","message":"complete identity verification before performing restricted financial actions"}}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}