package handler

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/config"
)

func TestSignJWT_IncludesJTIAndShortTTLAndVersion(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-jwt-secret", AccessTokenTTL: 15 * time.Minute}
	h := NewAuthHandler(nil, cfg)
	uid := uuid.New()

	tokenA, err := h.signJWT(uid, "alice", "user", 3)
	if err != nil {
		t.Fatalf("signJWT: %v", err)
	}
	tokenB, err := h.signJWT(uid, "alice", "user", 3)
	if err != nil {
		t.Fatalf("signJWT second: %v", err)
	}

	parse := func(raw string) jwt.MapClaims {
		t.Helper()
		parsed, err := jwt.Parse(raw, func(tk *jwt.Token) (any, error) {
			return []byte(cfg.JWTSecret), nil
		})
		if err != nil || !parsed.Valid {
			t.Fatalf("parse token: %v", err)
		}
		claims, ok := parsed.Claims.(jwt.MapClaims)
		if !ok {
			t.Fatal("claims are not MapClaims")
		}
		return claims
	}

	claimsA := parse(tokenA)
	claimsB := parse(tokenB)

	if claimsA["sub"] != uid.String() || claimsA["username"] != "alice" || claimsA["role"] != "user" {
		t.Fatalf("unexpected identity claims: %#v", claimsA)
	}
	jtiA, _ := claimsA["jti"].(string)
	jtiB, _ := claimsB["jti"].(string)
	if jtiA == "" || jtiB == "" || jtiA == jtiB {
		t.Fatalf("each token must carry a unique jti, got %q and %q", jtiA, jtiB)
	}
	if _, err := uuid.Parse(jtiA); err != nil {
		t.Fatalf("jti is not a UUID: %q", jtiA)
	}
	if int(claimsA["ver"].(float64)) != 3 {
		t.Fatalf("ver = %v, want 3", claimsA["ver"])
	}
	iat := int64(claimsA["iat"].(float64))
	exp := int64(claimsA["exp"].(float64))
	if exp-iat != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("ttl = %d seconds, want 900", exp-iat)
	}
}
