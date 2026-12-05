package platform

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"github.com/golang-jwt/jwt/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignedAccess(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("JWT_PUBLIC_KEY", hex.EncodeToString(pub))
	t.Setenv("JWT_SIGNING_SEED", hex.EncodeToString(key.Seed()))
	s, err := NewAccessSigner()
	if err != nil {
		t.Fatal(err)
	}
	id := UUID()
	token, _, err := s.Issue(id, "client")
	if err != nil {
		t.Fatal(err)
	}
	p, err := VerifyAccess(token)
	if err != nil || p.CustomerID != id || p.Role != "client" {
		t.Fatal("sesión inválida")
	}
	if _, err = VerifyAccess("x" + token); err == nil {
		t.Fatal("aceptó token modificado")
	}
	now := time.Now()
	for _, field := range []string{"iss", "aud", "iat", "exp", "sub", "role", "expired", "future"} {
		t.Run(field, func(t *testing.T) {
			c := jwt.MapClaims{"iss": issuer, "aud": audience, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "sub": id, "role": "client"}
			switch field {
			case "expired":
				c["iat"] = now.Add(-time.Hour).Unix()
				c["exp"] = now.Add(-time.Minute).Unix()
			case "future":
				c["iat"] = now.Add(time.Minute).Unix()
			default:
				delete(c, field)
			}
			raw, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, c).SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = VerifyAccess(raw); err == nil {
				t.Fatal("aceptó claims inválidos")
			}
		})
	}
}

func TestCrossOriginCookieWriteRejected(t *testing.T) {
	h := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }), nil, PublicAccountRoute)
	r := httptest.NewRequest("POST", "https://car.example/v1/auth/refresh", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://attacker.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin status %d", w.Code)
	}
}
