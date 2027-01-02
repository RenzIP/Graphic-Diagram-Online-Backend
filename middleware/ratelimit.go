package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// RateLimitCounter increments a fixed-window counter and returns the current
// count plus the remaining time until the window expires.
type RateLimitCounter interface {
	Increment(ctx context.Context, key string, window time.Duration) (count int, retryAfter time.Duration, err error)
}

type memoryRateLimitEntry struct {
	count     int
	expiresAt time.Time
}

// MemoryRateLimitStore is an in-process fixed-window counter used when Redis
// is unavailable (graceful degradation) and in unit tests.
type MemoryRateLimitStore struct {
	mu      sync.Mutex
	entries map[string]*memoryRateLimitEntry
	now     func() time.Time
}

// NewMemoryRateLimitStore creates an in-memory store. now may be nil.
func NewMemoryRateLimitStore(now func() time.Time) *MemoryRateLimitStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryRateLimitStore{entries: make(map[string]*memoryRateLimitEntry), now: now}
}

func (s *MemoryRateLimitStore) Increment(_ context.Context, key string, window time.Duration) (int, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	entry, ok := s.entries[key]
	if !ok || !now.Before(entry.expiresAt) {
		entry = &memoryRateLimitEntry{count: 0, expiresAt: now.Add(window)}
		s.entries[key] = entry
		// Opportunistic cleanup keeps the map bounded for long-running servers.
		if len(s.entries) > 10000 {
			for k, v := range s.entries {
				if !now.Before(v.expiresAt) {
					delete(s.entries, k)
				}
			}
		}
	}
	entry.count++
	return entry.count, entry.expiresAt.Sub(now), nil
}

// RedisRateLimitStore stores counters in Redis so limits apply across replicas.
// If Redis errors, it falls back to an in-memory store to keep auth available.
type RedisRateLimitStore struct {
	client   *goredis.Client
	fallback RateLimitCounter
}

var rateLimitScript = goredis.NewScript(`
local c = redis.call('INCR', KEYS[1])
if c == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
local ttl = redis.call('PTTL', KEYS[1])
if ttl < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return {c, ttl}
`)

// NewRedisRateLimitStore creates a Redis-backed store with a memory fallback.
func NewRedisRateLimitStore(client *goredis.Client) RateLimitCounter {
	if client == nil {
		return NewMemoryRateLimitStore(nil)
	}
	return &RedisRateLimitStore{client: client, fallback: NewMemoryRateLimitStore(nil)}
}

func (s *RedisRateLimitStore) Increment(ctx context.Context, key string, window time.Duration) (int, time.Duration, error) {
	ms := window.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	res, err := rateLimitScript.Run(ctx, s.client, []string{key}, ms).Result()
	if err != nil {
		log.Printf("[RateLimit] Redis error, falling back to memory: %v", err)
		return s.fallback.Increment(ctx, key, window)
	}
	values, ok := res.([]interface{})
	if !ok || len(values) < 2 {
		return s.fallback.Increment(ctx, key, window)
	}
	count, _ := values[0].(int64)
	ttl, _ := values[1].(int64)
	if ttl < 0 {
		ttl = ms
	}
	return int(count), time.Duration(ttl) * time.Millisecond, nil
}

// AuthRateLimitOptions configures the login/register rate limiter.
type AuthRateLimitOptions struct {
	Scope            string
	Limit            int
	Window           time.Duration
	Store            RateLimitCounter
	IdentifierFields []string
}

// AuthRateLimit limits authentication attempts per client IP and per
// identifier (username/email) in a fixed window. Keys are hashed so raw
// identifiers are never stored in Redis or logged.
func AuthRateLimit(opts AuthRateLimitOptions) fiber.Handler {
	if opts.Store == nil || opts.Limit <= 0 || opts.Window <= 0 {
		return func(c *fiber.Ctx) error { return c.Next() }
	}
	scope := opts.Scope
	if scope == "" {
		scope = "auth"
	}

	return func(c *fiber.Ctx) error {
		ctx := c.UserContext()
		keys := make([]string, 0, 1+len(opts.IdentifierFields))
		if ip := strings.TrimSpace(c.IP()); ip != "" {
			keys = append(keys, rateLimitKey(scope, "ip", ip))
		}
		for _, identifier := range extractIdentifiers(c.Body(), opts.IdentifierFields) {
			keys = append(keys, rateLimitKey(scope, "id", identifier))
		}

		limited := false
		var maxRetry time.Duration
		for _, key := range keys {
			count, retryAfter, err := opts.Store.Increment(ctx, key, opts.Window)
			if err != nil {
				log.Printf("[RateLimit] increment error scope=%s: %v", scope, err)
				continue
			}
			if count > opts.Limit {
				limited = true
				if retryAfter > maxRetry {
					maxRetry = retryAfter
				}
			}
		}

		if limited {
			seconds := int(math.Ceil(maxRetry.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			c.Set("Retry-After", strconv.Itoa(seconds))
			log.Printf("[SECURITY] rate_limit scope=%s method=%s path=%s ip=%s retry_after=%ds",
				scope, c.Method(), c.Path(), c.IP(), seconds)
			return pkg.WriteError(c, pkg.ErrRateLimited)
		}
		return c.Next()
	}
}

func rateLimitKey(scope, kind, value string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(value))))
	return "ratelimit:" + scope + ":" + kind + ":" + hex.EncodeToString(sum[:])
}

func extractIdentifiers(body []byte, fields []string) []string {
	if len(body) == 0 || len(fields) == 0 {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		value, ok := payload[field].(string)
		if !ok {
			continue
		}
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		if _, dup := seen[value]; dup {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
