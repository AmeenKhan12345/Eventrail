package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/AmeenKhan12345/Eventrail/internal/auth"
)

type fakeDeliveryService struct {
	cancelErr error
	replayErr error
}

func (f fakeDeliveryService) Cancel(context.Context, uuid.UUID, uuid.UUID) error {
	return f.cancelErr
}

func (f fakeDeliveryService) Replay(context.Context, uuid.UUID, uuid.UUID) error {
	return f.replayErr
}

func (f fakeDeliveryService) List(context.Context, uuid.UUID, ListFilter, string, int) (ListPage, error) {
	return ListPage{Deliveries: []Delivery{}}, nil
}

func (f fakeDeliveryService) Get(context.Context, uuid.UUID, uuid.UUID) (Detail, error) {
	return Detail{}, ErrNotFound
}

type fakeLookup struct {
	key auth.Key
}

func (f *fakeLookup) GetByPrefix(context.Context, string) (auth.Key, error) {
	return f.key, nil
}

func TestDeliveryHandlerStatuses(t *testing.T) {
	tenantID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	deliveryID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	tests := []struct {
		name       string
		path       string
		svc        fakeDeliveryService
		wantStatus int
		wantText   string
	}{
		{name: "cancel ok", path: "/v1/deliveries/" + deliveryID.String() + "/cancel", wantStatus: http.StatusNoContent},
		{name: "cancel not found", path: "/v1/deliveries/" + deliveryID.String() + "/cancel", svc: fakeDeliveryService{cancelErr: ErrNotFound}, wantStatus: http.StatusNotFound, wantText: "delivery not found"},
		{name: "cancel conflict", path: "/v1/deliveries/" + deliveryID.String() + "/cancel", svc: fakeDeliveryService{cancelErr: Conflict("delivery is not pending")}, wantStatus: http.StatusConflict, wantText: "delivery is not pending"},
		{name: "replay ok", path: "/v1/deliveries/" + deliveryID.String() + "/replay", wantStatus: http.StatusNoContent},
		{name: "replay conflict", path: "/v1/deliveries/" + deliveryID.String() + "/replay", svc: fakeDeliveryService{replayErr: Conflict("delivery is pending")}, wantStatus: http.StatusConflict, wantText: "delivery is pending"},
		{name: "bad id", path: "/v1/deliveries/not-a-uuid/cancel", wantStatus: http.StatusBadRequest, wantText: "invalid id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := deliveryRequest(t, tenantID, tt.svc, tt.path)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
			}
			if tt.wantText != "" && !strings.Contains(rec.Body.String(), tt.wantText) {
				t.Fatalf("body = %s", rec.Body.String())
			}
		})
	}
}

func deliveryRequest(t *testing.T, tenantID uuid.UUID, svc service, path string) *httptest.ResponseRecorder {
	t.Helper()
	plaintext, _, hash, err := auth.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Authorization", "Bearer "+plaintext)
	rec := httptest.NewRecorder()
	router := chi.NewRouter()
	router.Group(func(r chi.Router) {
		r.Use(auth.Tenant(&fakeLookup{key: auth.Key{TenantID: tenantID, Hash: hash}}, auth.RejectSessions{}))
		r.Mount("/v1/deliveries", NewHandler(svc).Routes())
	})
	router.ServeHTTP(rec, req)
	return rec
}
