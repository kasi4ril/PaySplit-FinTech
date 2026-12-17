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
		"user_id":      out.UserID,
		"email":        out.Email,
		"access_token": out.AccessToken,
		"token_type":   "Bearer",
		"email_sent":   out.EmailError == "",
		"message":      "Registration successful. Check your email for a verification code.",
		"user": map[string]any{
			"id":             out.UserID,
			"email":          out.Email,
			"role":           "CUSTOMER",
			"email_verified": false,
		},
	}
	if !h.isProd {
		resp["dev_verification_token"] = out.RawVerifyTokenDev
		resp["dev_otp"] = out.RawOTPDev
		if out.EmailError != "" {
			resp["dev_email_error"] = out.EmailError
		}
	}
	WriteJSON(w, http.StatusCreated, resp)
}

func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	// Codes and deep links are two entry points to the same outcome. Prefer the
	// code when both are present because it is the shorter-lived credential.
	if req.Code != "" {
		if err := h.authSvc.VerifyEmailWithOTP(r.Context(), req.Email, req.Code, clientIP(r)); err != nil {
			switch {
			case errors.Is(err, postgres.ErrInvalidOTP):
				WriteError(w, http.StatusBadRequest, "INVALID_OTP", "The code is incorrect or has expired.")
			case errors.Is(err, postgres.ErrOTPTooManyAttempts):
				WriteError(w, http.StatusTooManyRequests, "OTP_ATTEMPTS_EXCEEDED", err.Error())
			case errors.Is(err, service.ErrValidation):
				WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
			default:
				WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "email verification failed")
			}
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"message": "Email verified successfully."})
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

// ResendVerification reissues a verification code, rate limited per account.
func (h *AuthHandler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	code, err := h.authSvc.ResendEmailOTP(r.Context(), req.Email, clientIP(r))
	switch {
	case err == nil:
		resp := map[string]any{"message": "If that address needs verification, a new code is on its way."}
		if !h.isProd && code != "" {
			resp["dev_otp"] = code
		}
		WriteJSON(w, http.StatusOK, resp)
	case errors.Is(err, postgres.ErrOTPRateLimited):
		WriteError(w, http.StatusTooManyRequests, "OTP_RATE_LIMITED", "Please wait before requesting another code.")
	case errors.Is(err, service.ErrMailerUnavailable):
		WriteError(w, http.StatusServiceUnavailable, "MAIL_UNAVAILABLE", err.Error())
	case errors.Is(err, service.ErrValidation):
		WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	default:
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not resend code")
	}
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
		if errors.Is(err, service.ErrAccountSuspended) {
			WriteError(w, http.StatusForbidden, "ACCOUNT_SUSPENDED", err.Error())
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
		CountryCode       string `json:"country_code"`
		PhoneE164         string `json:"phone_e164"`
		ExpectedSalaryDay *int16 `json:"expected_salary_day"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	if err := h.authSvc.CompleteProfileSetup(r.Context(), userID, req.CountryCode, req.PhoneE164, req.ExpectedSalaryDay, clientIP(r)); err != nil {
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
