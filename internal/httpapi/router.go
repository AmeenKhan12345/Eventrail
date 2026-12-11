package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmeenKhan12345/Eventrail/internal/account"
	"github.com/AmeenKhan12345/Eventrail/internal/apikey"
	"github.com/AmeenKhan12345/Eventrail/internal/auth"
	"github.com/AmeenKhan12345/Eventrail/internal/delivery"
	"github.com/AmeenKhan12345/Eventrail/internal/endpoint"
	"github.com/AmeenKhan12345/Eventrail/internal/event"
	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
	"github.com/AmeenKhan12345/Eventrail/internal/secrets"
	"github.com/AmeenKhan12345/Eventrail/internal/stats"
	"github.com/AmeenKhan12345/Eventrail/internal/tenant"
	"github.com/AmeenKhan12345/Eventrail/web"
)

// Deps are the runtime values the routes need.
type Deps struct {
	Pool              *pgxpool.Pool
	OperatorAPIKey    string
	Box               *secrets.Box
	AllowInsecureURLs bool
	CookieSecure      bool
	PublicOrigin      string
	// DashboardFS overrides the embedded Vite build (tests inject a fake FS).
	// When nil, the API serves web.Dist().
	DashboardFS fs.FS
}

// NewRouter builds the API routes used by the server and the end-to-end tests.
func NewRouter(deps Deps) http.Handler {
	tenants := tenant.NewHandler(tenant.NewService(tenant.NewStore(deps.Pool)))
	endpoints := endpoint.NewHandler(endpoint.NewService(endpoint.NewStore(deps.Pool), deps.Box, deps.AllowInsecureURLs))
	events := event.NewHandler(event.NewService(event.NewStore(deps.Pool)))
	deliveries := delivery.NewHandler(delivery.NewService(delivery.NewStore(deps.Pool)))
	statsHandler := stats.NewHandler(stats.NewService(stats.NewStore(deps.Pool)))
	accountStore := account.NewStore(deps.Pool)
	// Limiter is per-process in-memory state for signup/login (see account.Limiter).
	accounts := account.NewHandler(
		account.NewService(accountStore, account.NewLimiter()),
		deps.CookieSecure,
	)
	apiKeys := apikey.NewHandler(apikey.NewService(apikey.NewStore(deps.Pool)))
	authStore := auth.NewStore(deps.Pool)

	dashboardFS := deps.DashboardFS
	if dashboardFS == nil {
		dashboardFS = web.Dist()
	}
	dash := newDashboard(dashboardFS, deps.CookieSecure)

	router := chi.NewRouter()
	router.Get("/healthz", healthz(deps.Pool))
	router.Mount("/v1/auth", accounts.Routes())
	router.Group(func(r chi.Router) {
		r.Use(auth.OperatorAccess(deps.OperatorAPIKey, authStore, authStore, authStore))
		r.Use(auth.CSRF(deps.PublicOrigin))
		r.Mount("/v1/tenants", tenants.Routes())
		r.Mount("/v1/operator/stats", statsHandler.OperatorRoutes())
	})
	router.Group(func(r chi.Router) {
		r.Use(auth.Tenant(authStore, authStore))
		r.Use(auth.CSRF(deps.PublicOrigin))
		r.Get("/v1/me", accounts.Me)
		r.Mount("/v1/endpoints", endpoints.Routes())
		r.Mount("/v1/events", events.Routes())
		r.Mount("/v1/deliveries", deliveries.Routes())
		r.Mount("/v1/stats", statsHandler.Routes())
		r.Group(func(r chi.Router) {
			r.Use(auth.SessionOnly)
			r.Mount("/v1/api-keys", apiKeys.Routes())
		})
	})

	// Unknown /v1 paths stay JSON 404. Other GETs fall through to the SPA.
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			httpx.WriteError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			httpx.WriteError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		dash.ServeHTTP(w, r)
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})
	return router
}

func isAPIPath(p string) bool {
	return p == "/v1" || strings.HasPrefix(p, "/v1/")
}

func healthz(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			slog.Error("healthz ping", "err", err)
			httpx.WriteError(w, http.StatusServiceUnavailable, "unavailable", "database unreachable")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
