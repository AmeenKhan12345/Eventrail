package httpapi

import (
	"log/slog"
	"net/http"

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
)

// Deps are the runtime values the routes need.
type Deps struct {
	Pool              *pgxpool.Pool
	OperatorAPIKey    string
	Box               *secrets.Box
	AllowInsecureURLs bool
	CookieSecure      bool
	PublicOrigin      string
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

	router := chi.NewRouter()
	router.Get("/healthz", healthz(deps.Pool))
	router.Mount("/v1/auth", accounts.Routes())
	router.Group(func(r chi.Router) {
		r.Use(auth.Operator(deps.OperatorAPIKey))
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
	return router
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
