package ws

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

// TicketClaims is the short-lived, single-use payload issued by the REST API
// and consumed when a WebSocket connection is upgraded.
type TicketClaims struct {
	UserID     uuid.UUID `json:"user_id"`
	Role       string    `json:"role"`
	Username   string    `json:"username"`
	DocumentID uuid.UUID `json:"document_id"`
}

// TicketStore issues and consumes one-time WebSocket tickets.
type TicketStore interface {
	Issue(ctx context.Context, claims TicketClaims, ttl time.Duration) (string, error)
	Consume(ctx context.Context, ticket string) (*TicketClaims, bool)
}

type memoryTicketEntry struct {
	claims    TicketClaims
	expiresAt time.Time
}

// MemoryTicketStore is an in-process single-use ticket store (fallback/tests).
type MemoryTicketStore struct {
	mu   sync.Mutex
	data map[string]memoryTicketEntry
	now  func() time.Time
}

func NewMemoryTicketStore() *MemoryTicketStore {
	return &MemoryTicketStore{data: make(map[string]memoryTicketEntry), now: time.Now}
}

func (s *MemoryTicketStore) Issue(_ context.Context, claims TicketClaims, ttl time.Duration) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := base64.RawURLEncoding.EncodeToString(buf)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, v := range s.data {
		if !now.Before(v.expiresAt) {
			delete(s.data, k)
		}
	}
	s.data[ticket] = memoryTicketEntry{claims: claims, expiresAt: now.Add(ttl)}
	return ticket, nil
}

func (s *MemoryTicketStore) Consume(_ context.Context, ticket string) (*TicketClaims, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.data[ticket]
	if !ok {
		return nil, false
	}
	delete(s.data, ticket)
	if !s.now().Before(entry.expiresAt) {
		return nil, false
	}
	claims := entry.claims
	return &claims, true
}

// RedisTicketStore stores tickets in Redis with GETDEL so they are single-use
// across API and WebSocket service instances.
type RedisTicketStore struct {
	client   *goredis.Client
	fallback *MemoryTicketStore
}

func NewTicketStore(client *goredis.Client) TicketStore {
	if client == nil {
		return NewMemoryTicketStore()
	}
	return &RedisTicketStore{client: client, fallback: NewMemoryTicketStore()}
}

func (s *RedisTicketStore) Issue(ctx context.Context, claims TicketClaims, ttl time.Duration) (string, error) {
	raw, err := s.fallback.Issue(ctx, claims, ttl)
	if err != nil {
		return "", err
	}
	// The fallback generated a random ticket; we reuse that random value as key.
	data, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	if err := s.client.Set(ctx, "ws:ticket:"+raw, data, ttl).Err(); err != nil {
		// Keep a local copy only if Redis write fails; normally Redis is source of truth.
		return raw, nil
	}
	// Remove the in-memory copy so tickets are validated centrally by Redis.
	s.fallback.Consume(ctx, raw)
	return raw, nil
}

func (s *RedisTicketStore) Consume(ctx context.Context, ticket string) (*TicketClaims, bool) {
	val, err := s.client.GetDel(ctx, "ws:ticket:"+ticket).Result()
	if err == nil {
		var claims TicketClaims
		if json.Unmarshal([]byte(val), &claims) != nil {
			return nil, false
		}
		return &claims, true
	}
	if errors.Is(err, goredis.Nil) {
		return nil, false
	}
	// Redis unavailable: fall back to local tickets if any.
	return s.fallback.Consume(ctx, ticket)
}

// HandleWebSocketTicket returns a Fiber handler for WebSocket connections.
// The client must present a single-use ticket issued by POST /api/ws-ticket;
// raw JWTs in the query string are no longer accepted.
func HandleWebSocketTicket(hub *Hub, tickets TicketStore, authz Authorizer) fiber.Handler {
	return HandleWebSocket(hub, tickets, authz)
}
