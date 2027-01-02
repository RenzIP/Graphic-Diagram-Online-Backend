package ws

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMemoryTicketStore_SingleUseAndExpiry(t *testing.T) {
	store := NewMemoryTicketStore()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	claims := TicketClaims{
		UserID:     uuid.New(),
		Role:       "user",
		Username:   "alice",
		DocumentID: uuid.New(),
	}
	ticket, err := store.Issue(context.Background(), claims, 30*time.Second)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	got, ok := store.Consume(context.Background(), ticket)
	if !ok || got == nil {
		t.Fatal("first Consume must succeed")
	}
	if got.UserID != claims.UserID || got.DocumentID != claims.DocumentID || got.Username != claims.Username {
		t.Fatalf("claims mismatch: %#v", got)
	}
	if _, ok := store.Consume(context.Background(), ticket); ok {
		t.Fatal("second Consume must fail (single-use)")
	}

	ticket2, err := store.Issue(context.Background(), claims, 30*time.Second)
	if err != nil {
		t.Fatalf("Issue2: %v", err)
	}
	now = now.Add(31 * time.Second)
	if _, ok := store.Consume(context.Background(), ticket2); ok {
		t.Fatal("expired ticket must be rejected")
	}
}
