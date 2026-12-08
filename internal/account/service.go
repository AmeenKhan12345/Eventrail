package account

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
)

const (
	maxEmailLen    = 254
	minPasswordLen = 10
	maxPasswordLen = 128
	maxTenantName  = 100
	loginFailMsg   = "invalid email or password"
)

// store is what the service needs. *Store satisfies it.
type store interface {
	CreateOwnerWithTenant(ctx context.Context, tenantName, email, passwordHash string) (User, Tenant, error)
	GetByEmail(ctx context.Context, email string) (User, string, error)
	TouchLastLogin(ctx context.Context, userID uuid.UUID) error
	CreateSession(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time, userAgent string) (Session, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error)
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
	GetTenant(ctx context.Context, id uuid.UUID) (Tenant, error)
	GetUserByID(ctx context.Context, tenantID, userID uuid.UUID) (User, error)
}

// limiterGate is the rate-limit surface the service needs. *Limiter satisfies it.
type limiterGate interface {
	Allow(key string) (bool, time.Duration)
}

// Service holds signup/login rules.
type Service struct {
	store   store
	limiter limiterGate
	now     func() time.Time

	dummyOnce sync.Once
	dummyHash string
}

// NewService returns an account service. limiter may be nil (no rate limiting).
func NewService(store store, limiter limiterGate) *Service {
	return &Service{store: store, limiter: limiter, now: time.Now}
}

// Signup creates a tenant and owner user, then a session. No API key is created.
func (s *Service) Signup(ctx context.Context, email, password, tenantName, userAgent, remoteIP string) (SignupResult, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return SignupResult{}, err
	}
	if err := validatePassword(password); err != nil {
		return SignupResult{}, err
	}
	tenantName, err = normalizeTenantName(tenantName)
	if err != nil {
		return SignupResult{}, err
	}
	if err := s.checkRateLimit(remoteIP, email); err != nil {
		return SignupResult{}, err
	}

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return SignupResult{}, err
	}
	user, tenant, err := s.store.CreateOwnerWithTenant(ctx, tenantName, email, passwordHash)
	if err != nil {
		return SignupResult{}, err
	}
	token, err := s.createSession(ctx, user.ID, userAgent)
	if err != nil {
		return SignupResult{}, err
	}
	return SignupResult{User: user, Tenant: tenant, Token: token}, nil
}

// Login verifies credentials and creates a session.
// Unknown email, wrong password, and disabled users share the same error.
func (s *Service) Login(ctx context.Context, email, password, userAgent, remoteIP string) (LoginResult, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return LoginResult{}, err
	}
	if err := validatePassword(password); err != nil {
		// Still present as validation for empty/short passwords on login.
		// Spec focuses on unknown/wrong/disabled → 401; bad shape → 400 is fine.
		return LoginResult{}, err
	}
	if err := s.checkRateLimit(remoteIP, email); err != nil {
		return LoginResult{}, err
	}

	user, passwordHash, err := s.store.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_, _ = auth.VerifyPassword(password, s.dummyPasswordHash())
			return LoginResult{}, ErrUnauthorized
		}
		return LoginResult{}, err
	}
	ok, err := auth.VerifyPassword(password, passwordHash)
	if err != nil || !ok {
		return LoginResult{}, ErrUnauthorized
	}
	if user.DisabledAt != nil {
		return LoginResult{}, ErrUnauthorized
	}
	if err := s.store.TouchLastLogin(ctx, user.ID); err != nil {
		return LoginResult{}, err
	}
	token, err := s.createSession(ctx, user.ID, userAgent)
	if err != nil {
		return LoginResult{}, err
	}
	user.LastLoginAt = ptrTime(s.now().UTC())
	return LoginResult{User: user, Token: token}, nil
}

// Logout deletes the session for the cookie token. Missing/expired is still OK.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.store.DeleteSessionByTokenHash(ctx, hashSessionToken(token))
}

// LookupSession returns a live session for the cookie token.
func (s *Service) LookupSession(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrUnauthorized
	}
	session, err := s.store.GetSessionByTokenHash(ctx, hashSessionToken(token))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Session{}, ErrUnauthorized
		}
		return Session{}, err
	}
	return session, nil
}

func (s *Service) createSession(ctx context.Context, userID uuid.UUID, userAgent string) (string, error) {
	plaintext, hash, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = s.store.CreateSession(ctx, userID, hash, sessionExpiry(s.now().UTC()), userAgent)
	if err != nil {
		return "", err
	}
	return plaintext, nil
}

func (s *Service) checkRateLimit(remoteIP, email string) error {
	if s.limiter == nil {
		return nil
	}
	for _, key := range []string{"ip:" + remoteIP, "email:" + email} {
		ok, retry := s.limiter.Allow(key)
		if !ok {
			return &RateLimitedError{RetryAfter: retry}
		}
	}
	return nil
}

func (s *Service) dummyPasswordHash() string {
	s.dummyOnce.Do(func() {
		hash, err := auth.HashPassword("timing-dummy-password-not-a-secret")
		if err != nil {
			panic(err)
		}
		s.dummyHash = hash
	})
	return s.dummyHash
}

func normalizeEmail(raw string) (string, error) {
	email := strings.TrimSpace(strings.ToLower(raw))
	if email == "" {
		return "", InvalidInput("email is required")
	}
	if len(email) > maxEmailLen {
		return "", InvalidInput("email must be at most 254 characters")
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", InvalidInput("email is invalid")
	}
	return email, nil
}

func validatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < minPasswordLen {
		return InvalidInput("password must be at least 10 characters")
	}
	if n > maxPasswordLen {
		return InvalidInput("password must be at most 128 characters")
	}
	return nil
}

func normalizeTenantName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", InvalidInput("tenant_name is required")
	}
	if utf8.RuneCountInString(name) > maxTenantName {
		return "", InvalidInput("tenant_name must be at most 100 characters")
	}
	return name, nil
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
