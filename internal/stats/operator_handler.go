package stats

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/AmeenKhan12345/Eventrail/internal/httpx"
)

// OperatorRoutes returns cross-tenant stats routes. Mount them behind auth.Operator.
func (h *Handler) OperatorRoutes() chi.Router {
	r := chi.NewRouter()
	r.Get("/queue", h.operatorQueue)
	r.Get("/summary", h.operatorSummary)
	return r
}

func (h *Handler) operatorQueue(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Queue(r.Context())
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) operatorSummary(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.OperatorSummary(r.Context(), r.URL.Query().Get("window"))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
