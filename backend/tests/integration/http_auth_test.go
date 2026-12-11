package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
)

func TestHTTP_EndToEndAuthAndOnboarding(t *testing.T) {
	repo := setupTestDB(t)
	authSvc := service.NewAuthService(repo, nil, "super-secret-test-jwt-key-32-chars!!", "http://localhost:5173")
	authHandler := handlers.NewAuthHandler(authSvc, repo, false)

	router := httptransport.NewRouter(httptransport.RouterDeps{
		AuthService: authSvc,
		AuthHandler: authHandler,
	})

	// 1. Health check
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", rec.Code)
	}

	// 2. Register
	regBody := `{"first_name":"Ada","last_name":"Obi","email":"ada@example.com","password":"Password123!","confirm_password":"Password123!"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(regBody))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d: %s", rec.Code, rec.Body.String())
	}

	var regResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &regResp)
	verifyToken, _ := regResp["dev_verification_token"].(string)

	// 3. Verify email
	verBody, _ := json.Marshal(map[string]string{"token": verifyToken})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/verify-email", bytes.NewReader(verBody))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on verify-email, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Login
	loginBody := `{"email":"ada@example.com","password":"Password123!"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(loginBody))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d", rec.Code)
	}
	var loginResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)
	jwtToken := loginResp["access_token"].(string)

	// 5. Complete profile setup
	profBody := `{"country_code":"NG","phone_e164":"+2348099998888"}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/profile-setup", bytes.NewBufferString(profBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on profile-setup, got %d: %s", rec.Code, rec.Body.String())
	}
}
