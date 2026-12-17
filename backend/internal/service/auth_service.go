package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrValidation         = errors.New("validation failed")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrAccountSuspended   = errors.New("this account has been suspended")
	ErrEmailNotVerified   = errors.New("email verification required before performing this action")
	ErrMailerUnavailable  = errors.New("email delivery is not configured on this server")
)

const (
	otpTTL            = 10 * time.Minute
	otpResendCooldown = 60 * time.Second
	otpLength         = 6
)

type AuthClaims struct {
	UserID string `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

type AuthService struct {
	repo        *postgres.AuthRepository
	mailer      ports.EmailSender
	jwtSecret   []byte
	frontendURL string
}

func NewAuthService(repo *postgres.AuthRepository, mailer ports.EmailSender, jwtSecret, frontendURL string) *AuthService {
	return &AuthService{
		repo:        repo,
		mailer:      mailer,
		jwtSecret:   []byte(jwtSecret),
		frontendURL: strings.TrimRight(frontendURL, "/"),
	}
}

type RegisterInput struct {
	FirstName       string
	LastName        string
	Email           string
	Password        string
	ConfirmPassword string
}

type RegisterOutput struct {
	UserID            string
	Email             string
	AccessToken       string
	RawVerifyTokenDev string // Returned only in non-production environments for automated tests
	RawOTPDev         string // Returned only in non-production environments for automated tests
	EmailError        string // Non-empty when the verification email could not be delivered
}

func (s *AuthService) Register(ctx context.Context, in RegisterInput, ip string) (RegisterOutput, error) {
	first := strings.TrimSpace(in.FirstName)
	last := strings.TrimSpace(in.LastName)
	email := strings.ToLower(strings.TrimSpace(in.Email))

	if first == "" || last == "" {
		return RegisterOutput{}, fmt.Errorf("%w: first and last name are required", ErrValidation)
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return RegisterOutput{}, fmt.Errorf("%w: invalid email address", ErrValidation)
	}
	if len(in.Password) < 8 {
		return RegisterOutput{}, fmt.Errorf("%w: password must be at least 8 characters", ErrValidation)
	}
	if in.Password != in.ConfirmPassword {
		return RegisterOutput{}, fmt.Errorf("%w: passwords do not match", ErrValidation)
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
	if err != nil {
		return RegisterOutput{}, err
	}

	rawToken, tokenHash, err := generateVerificationToken()
	if err != nil {
		return RegisterOutput{}, err
	}

	user, err := s.repo.CreateUserWithToken(
		ctx, email, string(hashBytes), first, last, tokenHash, time.Now().Add(24*time.Hour),
	)
	if err != nil {
		return RegisterOutput{}, err
	}

	_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "USER_REGISTERED", "USER", user.ID, ip, map[string]any{
		"email": user.Email,
	})

	otpCode, err := s.issueOTP(ctx, user, postgres.OTPPurposeEmailVerification)
	if err != nil {
		return RegisterOutput{}, err
	}
	emailErr := s.sendVerificationEmail(ctx, user, otpCode, rawToken)

	accessToken, err := s.IssueJWT(user.ID, user.Role)
	if err != nil {
		return RegisterOutput{}, err
	}

	var emailErrMsg string
	if emailErr != nil {
		emailErrMsg = emailErr.Error()
	}

	return RegisterOutput{
		UserID:            user.ID,
		Email:             user.Email,
		AccessToken:       accessToken,
		RawVerifyTokenDev: rawToken,
		RawOTPDev:         otpCode,
		EmailError:        emailErrMsg,
	}, nil
}

// issueOTP generates a fresh code, stores only its HMAC, and returns the raw
// value for delivery. The code never touches the database in plaintext.
func (s *AuthService) issueOTP(ctx context.Context, user postgres.UserRecord, purpose string) (string, error) {
	code, err := generateOTP()
	if err != nil {
		return "", err
	}
	if err := s.repo.CreateEmailOTP(ctx, user.ID, s.hashOTP(code), purpose, time.Now().Add(otpTTL)); err != nil {
		return "", fmt.Errorf("store otp: %w", err)
	}
	return code, nil
}

func (s *AuthService) sendVerificationEmail(ctx context.Context, user postgres.UserRecord, code, rawToken string) error {
	if s.mailer == nil {
		return ErrMailerUnavailable
	}
	verifyLink := fmt.Sprintf("%s/verify-email?token=%s", s.frontendURL, rawToken)
	if err := s.mailer.Send(ctx, VerificationEmail(user.FirstName, user.Email, code, verifyLink)); err != nil {
		return fmt.Errorf("%w: %v", ErrMailerUnavailable, err)
	}
	return nil
}

// VerifyEmailWithOTP validates a six-digit code submitted for an address.
func (s *AuthService) VerifyEmailWithOTP(ctx context.Context, email, code, ip string) error {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	cleanCode := strings.TrimSpace(code)
	if cleanEmail == "" || cleanCode == "" {
		return fmt.Errorf("%w: email and code are required", ErrValidation)
	}

	user, err := s.repo.GetUserByEmail(ctx, cleanEmail)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			// Do not disclose which emails exist.
			return postgres.ErrInvalidOTP
		}
		return err
	}

	if err := s.repo.ConsumeEmailOTP(ctx, user.ID, s.hashOTP(cleanCode), postgres.OTPPurposeEmailVerification); err != nil {
		_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "EMAIL_OTP_FAILED", "USER", user.ID, ip, nil)
		return err
	}

	_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "EMAIL_VERIFIED", "USER", user.ID, ip, nil)
	return nil
}

// ResendEmailOTP issues a new code subject to a cooldown, replacing any prior
// one. It returns the raw code so callers may surface it in non-production.
func (s *AuthService) ResendEmailOTP(ctx context.Context, email, ip string) (string, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if cleanEmail == "" {
		return "", fmt.Errorf("%w: email is required", ErrValidation)
	}

	user, err := s.repo.GetUserByEmail(ctx, cleanEmail)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			// Respond identically for unknown addresses to avoid enumeration.
			return "", nil
		}
		return "", err
	}
	if user.EmailVerifiedAt != nil {
		return "", nil
	}

	lastSent, err := s.repo.LastOTPRequestedAt(ctx, user.ID, postgres.OTPPurposeEmailVerification)
	if err != nil {
		return "", err
	}
	if !lastSent.IsZero() && time.Since(lastSent) < otpResendCooldown {
		return "", postgres.ErrOTPRateLimited
	}

	code, err := s.issueOTP(ctx, user, postgres.OTPPurposeEmailVerification)
	if err != nil {
		return "", err
	}
	// The link token is regenerated too so both channels stay in sync.
	rawToken, tokenHash, err := generateVerificationToken()
	if err != nil {
		return "", err
	}
	if err := s.repo.ReplaceVerificationToken(ctx, user.ID, tokenHash, time.Now().Add(24*time.Hour)); err != nil {
		return "", err
	}
	if err := s.sendVerificationEmail(ctx, user, code, rawToken); err != nil {
		return "", err
	}

	_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "EMAIL_OTP_RESENT", "USER", user.ID, ip, nil)
	return code, nil
}

func (s *AuthService) VerifyEmail(ctx context.Context, rawToken, ip string) error {
	if strings.TrimSpace(rawToken) == "" {
		return postgres.ErrInvalidToken
	}
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])

	userID, err := s.repo.VerifyEmailByTokenHash(ctx, tokenHash)
	if err != nil {
		return err
	}

	_ = s.repo.WriteAuditLog(ctx, &userID, "CUSTOMER", "EMAIL_VERIFIED", "USER", userID, ip, nil)
	return nil
}

func (s *AuthService) Login(ctx context.Context, email, password, ip string) (string, postgres.UserRecord, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	user, err := s.repo.GetUserByEmail(ctx, cleanEmail)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return "", postgres.UserRecord{}, ErrInvalidCredentials
		}
		return "", postgres.UserRecord{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "LOGIN_FAILED", "USER", user.ID, ip, nil)
		return "", postgres.UserRecord{}, ErrInvalidCredentials
	}

	// Suspension is enforced after the password check so account standing is
	// never disclosed to someone who does not know the password.
	if user.Status == "SUSPENDED" {
		_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "LOGIN_BLOCKED_SUSPENDED", "USER", user.ID, ip, nil)
		return "", postgres.UserRecord{}, ErrAccountSuspended
	}

	token, err := s.IssueJWT(user.ID, user.Role)
	if err != nil {
		return "", postgres.UserRecord{}, err
	}

	_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "LOGIN_SUCCESS", "USER", user.ID, ip, nil)
	return token, user, nil
}

func (s *AuthService) CompleteProfileSetup(ctx context.Context, userID, countryCode, phoneE164 string, expectedSalaryDay *int16, ip string) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	// FR-01: User cannot proceed to profile setup until email is verified
	if user.EmailVerifiedAt == nil {
		return ErrEmailNotVerified
	}

	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	phone := strings.TrimSpace(phoneE164)
	if len(cc) != 2 && len(cc) != 3 {
		return fmt.Errorf("%w: valid country code required", ErrValidation)
	}
	if len(phone) < 8 || !strings.HasPrefix(phone, "+") {
		return fmt.Errorf("%w: phone number must be in E.164 format (e.g. +2348012345678)", ErrValidation)
	}
	if expectedSalaryDay != nil && (*expectedSalaryDay < 1 || *expectedSalaryDay > 31) {
		return fmt.Errorf("%w: expected salary day must be between 1 and 31", ErrValidation)
	}

	if err := s.repo.UpdateProfileSetup(ctx, userID, cc, phone, expectedSalaryDay); err != nil {
		return err
	}

	meta := map[string]any{"country_code": cc}
	if expectedSalaryDay != nil {
		meta["expected_salary_day"] = *expectedSalaryDay
	}
	_ = s.repo.WriteAuditLog(ctx, &userID, user.Role, "PROFILE_SETUP_COMPLETED", "USER", userID, ip, meta)
	return nil
}

func (s *AuthService) IssueJWT(userID, role string) (string, error) {
	claims := AuthClaims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "paysplit-api",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(s.jwtSecret)
}

func (s *AuthService) ParseJWT(tokenStr string) (*AuthClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AuthClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*AuthClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token claims")
	}
	return claims, nil
}

func generateVerificationToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(raw))
	hash = hex.EncodeToString(sum[:])
	return raw, hash, nil
}

// generateOTP produces a uniformly random zero-padded numeric code. Six digits
// give a 1-in-a-million guess per attempt, and the per-code attempt budget caps
// the total number of guesses against any single issued code.
func generateOTP() (string, error) {
	max := big.NewInt(1)
	for i := 0; i < otpLength; i++ {
		max.Mul(max, big.NewInt(10))
	}
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", otpLength, n.Int64()), nil
}

// hashOTP keys the code with the server secret so a database leak alone cannot
// be brute-forced offline in a million hashes. The raw code is never stored.
func (s *AuthService) hashOTP(code string) string {
	mac := hmac.New(sha256.New, s.jwtSecret)
	mac.Write([]byte(strings.TrimSpace(code)))
	return hex.EncodeToString(mac.Sum(nil))
}
