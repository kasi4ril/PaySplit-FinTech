package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type KycHandler struct {
	kycSvc  *service.KycService
	kycRepo *postgres.KycBankingRepository
}

func NewKycHandler(kycSvc *service.KycService, kycRepo *postgres.KycBankingRepository) *KycHandler {
	return &KycHandler{kycSvc: kycSvc, kycRepo: kycRepo}
}

func (h *KycHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	rec, err := h.kycRepo.GetKycByUserID(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusNotFound, "KYC_NOT_FOUND", "kyc record not found")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"status":           rec.Status,
		"liveness_status":  rec.LivenessStatus,
		"region":           rec.Region,
		"id_type":          rec.IDType,
		"id_masked":        rec.IDMasked,
		"rejection_reason": rec.RejectionReason,
		"verified_at":      rec.VerifiedAt,
	})
}

func (h *KycHandler) SubmitNigeriaKyc(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	var req struct {
		IDType       string `json:"id_type"`
		IDNumber     string `json:"id_number"`
		SelfieBase64 string `json:"selfie_base64"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	rec, va, err := h.kycSvc.SubmitNigeriaKyc(r.Context(), service.SubmitKycInput{
		UserID:       userID,
		IDType:       req.IDType,
		IDNumber:     req.IDNumber,
		SelfieBase64: req.SelfieBase64,
	}, clientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrEmailNotVerified), errors.Is(err, service.ErrProfileIncomplete):
			WriteError(w, http.StatusForbidden, "ONBOARDING_INCOMPLETE", err.Error())
		case errors.Is(err, service.ErrKycAlreadyApproved):
			WriteError(w, http.StatusConflict, "KYC_ALREADY_APPROVED", err.Error())
		case errors.Is(err, service.ErrValidation):
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		default:
			WriteError(w, http.StatusBadGateway, "VERIFICATION_PROVIDER_ERROR", err.Error())
		}
		return
	}

	resp := map[string]any{
		"kyc": map[string]any{
			"status":          rec.Status,
			"liveness_status": rec.LivenessStatus,
			"id_type":         rec.IDType,
			"id_masked":       rec.IDMasked,
		},
	}
	if va != nil {
		resp["virtual_account"] = map[string]any{
			"account_number": va.AccountNumber,
			"account_name":   va.AccountName,
			"bank_name":      va.BankName,
			"status":         va.Status,
		}
	}
	WriteJSON(w, http.StatusOK, resp)
}

func (h *KycHandler) GetSalaryAccount(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	va, err := h.kycRepo.GetVirtualAccountByUserID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "SALARY_ACCOUNT_NOT_PROVISIONED", "salary account has not been provisioned yet")
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to fetch salary account")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"id":             va.ID,
		"account_number": va.AccountNumber,
		"account_name":   va.AccountName,
		"bank_name":      va.BankName,
		"status":         va.Status,
	})
}