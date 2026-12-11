package handlers

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"

	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type AuthHandler struct {
	authSvc *service.AuthService
	repo    *postgres.AuthRepository
	isProd  bool
}

func NewAuthHandler(authSvc *service.AuthService, repo *postgres.AuthRepository, isProd bool) *AuthHandler {
	return &AuthHandler{authSvc: authSvc, repo: repo, isProd: isProd}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FirstName       string `json:"first_name"`
		LastName        string `json:"last_name"`
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	out, err := h.authSvc.Register(r.Context(), service.RegisterInput{
		FirstName:       req.FirstName,
		LastName:        req.LastName,
		Email:           req.Email,
		Password:        req.Password,
		ConfirmPassword: req.ConfirmPassword,
	}, clientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrDuplicateEmail):
			WriteError(w, http.StatusConflict, "EMAIL_EXISTS", err.Error())
		case errors.Is(err, service.ErrValidation):
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create account")
		}
		return
	}

	resp := map[string]any{
		"user_id": out.UserID,
		"email":   out.Email,
		"message": "Registration successful. Please verify your email.",
	}
	if !h.isProd {
		resp["dev_verification_token"] = out.RawVerifyTokenDev
	}
	WriteJSON(w, http.StatusCreated, resp)
}

func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	if err := h.authSvc.VerifyEmail(r.Context(), req.Token, clientIP(r)); err != nil {
		if errors.Is(err, postgres.ErrInvalidToken) {
			WriteError(w, http.StatusBadRequest, "INVALID_TOKEN", err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "email verification failed")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]string{
		"message": "Email verified successfully.",
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	token, user, err := h.authSvc.Login(r.Context(), req.Email, req.Password, clientIP(r))
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "login failed")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"user": map[string]any{
			"id":             user.ID,
			"email":          user.Email,
			"role":           user.Role,
			"first_name":     user.FirstName,
			"last_name":      user.LastName,
			"email_verified": user.EmailVerifiedAt != nil,
			"country_code":   user.CountryCode,
			"phone_e164":     user.PhoneE164,
		},
	})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	user, err := h.repo.GetUserByID(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "user not found")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"id":                  user.ID,
		"email":               user.Email,
		"role":                user.Role,
		"first_name":          user.FirstName,
		"last_name":           user.LastName,
		"email_verified":      user.EmailVerifiedAt != nil,
		"country_code":        user.CountryCode,
		"phone_e164":          user.PhoneE164,
		"expected_salary_day": user.ExpectedSalaryDay,
	})
}

func (h *AuthHandler) CompleteProfileSetup(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	var req struct {
		CountryCode string `json:"country_code"`
		PhoneE164   string `json:"phone_e164"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	if err := h.authSvc.CompleteProfileSetup(r.Context(), userID, req.CountryCode, req.PhoneE164, clientIP(r)); err != nil {
		switch {
		case errors.Is(err, service.ErrEmailNotVerified):
			WriteError(w, http.StatusForbidden, "EMAIL_NOT_VERIFIED", err.Error())
		case errors.Is(err, service.ErrValidation):
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update profile")
		}
		return
	}

	WriteJSON(w, http.StatusOK, map[string]string{
		"message": "Profile setup completed.",
	})
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return fwd
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
