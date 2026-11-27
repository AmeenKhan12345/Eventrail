package page

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultLimit is used when the client omits limit.
	DefaultLimit = 20
	// MaxLimit is the largest page the API will return.
	MaxLimit = 100
)

// Cursor is one keyset position: created_at then id, newest first.
type Cursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

// Encode turns a cursor into an opaque URL-safe string.
func Encode(c Cursor) string {
	raw, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Decode parses an opaque cursor. An empty string means the first page.
func Decode(raw string) (Cursor, error) {
	if raw == "" {
		return Cursor{}, nil
	}
	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Cursor{}, fmt.Errorf("cursor is invalid")
	}
	var c Cursor
	if err := json.Unmarshal(body, &c); err != nil {
		return Cursor{}, fmt.Errorf("cursor is invalid")
	}
	if c.ID == uuid.Nil || c.CreatedAt.IsZero() {
		return Cursor{}, fmt.Errorf("cursor is invalid")
	}
	return c, nil
}

// ClampLimit applies the default and max page size.
func ClampLimit(limit int) int {
	if limit <= 0 {
		return DefaultLimit
	}
	if limit > MaxLimit {
		return MaxLimit
	}
	return limit
}
