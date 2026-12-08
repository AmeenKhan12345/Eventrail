package account

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

const maxBodyBytes = 1 << 20

// service is what the handler needs. *Service satisfies it.
type service interface {
	Signup(ctx context.Context, email, password, tenantName, userAgent, remoteIP string) (SignupResult, error)
	Login(ctx context.Context, email, password, userAgent, remoteIP string) (LoginResult, error)
	Logout(ctx context.Context, token string) error
	Me(ctx context.Context, principal auth.Principal) (MeResult, error)
}

// Handler serves account auth routes.
type Handler struct {
	svc          service
	cookieSecure bool
}

// NewHandler returns a handler. cookieSecure sets the Secure cookie flag.
func NewHandler(svc service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

// Routes returns public auth routes (no API-key middleware).
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/signup", h.signup)
	r.Post("/login", h.login)
	r.Post("/logout", h.logout)
	return r
}

type signupRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	TenantName string `json:"tenant_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID          uuid.UUID  `json:"id"`
	TenantID    uuid.UUID  `json:"tenant_id"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

type tenantResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type signupResponse struct {
	User   userResponse   `json:"user"`
	Tenant tenantResponse `json:"tenant"`
}

type loginResponse struct {
	User userResponse `json:"user"`
}

func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	var req signupRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	out, err := h.svc.Signup(r.Context(), req.Email, req.Password, req.TenantName, r.UserAgent(), clientIP(r))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	h.setSessionCookie(w, out.Token)
	httpx.WriteJSON(w, http.StatusCreated, signupResponse{
		User:   toUserResponse(out.User),
		Tenant: toTenantResponse(out.Tenant),
	})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", "invalid json")
		return
	}
	out, err := h.svc.Login(r.Context(), req.Email, req.Password, r.UserAgent(), clientIP(r))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	h.setSessionCookie(w, out.Token)
	httpx.WriteJSON(w, http.StatusOK, loginResponse{User: toUserResponse(out.User)})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token := ""
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		token = c.Value
	}
	if err := h.svc.Logout(r.Context(), token); err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrInvalidInput) {
		message := err.Error()
		var invalid *ValidationError
		if errors.As(err, &invalid) {
			message = invalid.Message
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", message)
		return
	}
	if errors.Is(err, ErrConflict) {
		message := err.Error()
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			message = conflict.Message
		}
		httpx.WriteError(w, http.StatusConflict, "conflict", message)
		return
	}
	if errors.Is(err, ErrUnauthorized) {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", loginFailMsg)
		return
	}
	if errors.Is(err, ErrRateLimited) {
		retry := time.Minute
		var limited *RateLimitedError
		if errors.As(err, &limited) && limited.RetryAfter > 0 {
			retry = limited.RetryAfter
		}
		secs := int(retry.Seconds())
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	slog.Error("account request", "err", err, "method", r.Method, "path", r.URL.Path)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}

func toUserResponse(user User) userResponse {
	return userResponse{
		ID:          user.ID,
		TenantID:    user.TenantID,
		Email:       user.Email,
		Role:        user.Role,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		LastLoginAt: user.LastLoginAt,
	}
}

func toTenantResponse(tenant Tenant) tenantResponse {
	return tenantResponse{
		ID:        tenant.ID,
		Name:      tenant.Name,
		CreatedAt: tenant.CreatedAt,
		UpdatedAt: tenant.UpdatedAt,
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dest)
}
