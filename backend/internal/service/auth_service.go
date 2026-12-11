package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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
	ErrEmailNotVerified   = errors.New("email verification required before performing this action")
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
	RawVerifyTokenDev string // Returned only in non-production environments for automated tests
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

	if s.mailer != nil {
		verifyLink := fmt.Sprintf("%s/verify-email?token=%s", s.frontendURL, rawToken)
		_ = s.mailer.Send(ctx, ports.EmailMessage{
			ToEmail: user.Email,
			ToName:  user.FirstName,
			Subject: "Verify your PaySplit account",
			HTML:    fmt.Sprintf("<p>Hi %s,</p><p>Click <a href=\"%s\">here</a> to verify your PaySplit email address.</p>", user.FirstName, verifyLink),
		})
	}

	return RegisterOutput{
		UserID:            user.ID,
		Email:             user.Email,
		RawVerifyTokenDev: rawToken,
	}, nil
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

	token, err := s.IssueJWT(user.ID, user.Role)
	if err != nil {
		return "", postgres.UserRecord{}, err
	}

	_ = s.repo.WriteAuditLog(ctx, &user.ID, user.Role, "LOGIN_SUCCESS", "USER", user.ID, ip, nil)
	return token, user, nil
}

func (s *AuthService) CompleteProfileSetup(ctx context.Context, userID, countryCode, phoneE164, ip string) error {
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

	if err := s.repo.UpdateProfileSetup(ctx, userID, cc, phone); err != nil {
		return err
	}

	_ = s.repo.WriteAuditLog(ctx, &userID, user.Role, "PROFILE_SETUP_COMPLETED", "USER", userID, ip, map[string]any{
		"country_code": cc,
	})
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
