package page

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCursorRoundTrip(t *testing.T) {
	want := Cursor{
		CreatedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		ID:        uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
	}
	got, err := Decode(Encode(want))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) || got.ID != want.ID {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDecodeRejectsBadCursor(t *testing.T) {
	tests := []string{"%%%", "not-base64-json", Encode(Cursor{})}
	for _, raw := range tests {
		if _, err := Decode(raw); err == nil {
			t.Fatalf("Decode(%q) succeeded", raw)
		}
	}
	if _, err := Decode(""); err != nil {
		t.Fatalf("empty cursor: %v", err)
	}
}

func TestClampLimit(t *testing.T) {
	if ClampLimit(0) != DefaultLimit || ClampLimit(-1) != DefaultLimit {
		t.Fatal("default")
	}
	if ClampLimit(50) != 50 {
		t.Fatal("passthrough")
	}
	if ClampLimit(1000) != MaxLimit {
		t.Fatal("max")
	}
}
