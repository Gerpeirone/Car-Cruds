package platform

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const issuer = "car-cruds/customers"
const audience = "car-cruds/api"

type accessClaims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

func (c accessClaims) Validate() error {
	if _, err := uuid.Parse(c.Subject); err != nil || c.IssuedAt == nil || c.ExpiresAt == nil || !c.ExpiresAt.After(c.IssuedAt.Time) {
		return errors.New("claims de sesión inválidos")
	}
	switch c.Role {
	case "client", "employee", "admin":
		return nil
	}
	return errors.New("rol de cuenta inválido")
}

func verificationKey() (ed25519.PublicKey, error) {
	key, err := hex.DecodeString(os.Getenv("JWT_PUBLIC_KEY"))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("JWT_PUBLIC_KEY inválida")
	}
	return ed25519.PublicKey(key), nil
}

type AccessSigner struct {
	private ed25519.PrivateKey
	ttl     time.Duration
}

func NewAccessSigner() (*AccessSigner, error) {
	seed, err := hex.DecodeString(os.Getenv("JWT_SIGNING_SEED"))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("JWT_SIGNING_SEED inválida")
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub, err := verificationKey()
	if err != nil || !key.Public().(ed25519.PublicKey).Equal(pub) {
		return nil, errors.New("par de claves JWT incompatible")
	}
	ttl, err := time.ParseDuration(Env("JWT_ACCESS_TTL", "15m"))
	if err != nil || ttl < time.Second || ttl > time.Hour {
		return nil, errors.New("JWT_ACCESS_TTL debe estar entre 1s y 1h")
	}
	return &AccessSigner{key, ttl}, nil
}

func (s *AccessSigner) Issue(subject, role string) (string, time.Time, error) {
	now := time.Now().UTC().Truncate(time.Second)
	expiry := now.Add(s.ttl)
	claims := accessClaims{jwt.RegisteredClaims{Subject: subject, Issuer: issuer, Audience: jwt.ClaimStrings{audience}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiry)}, role}
	if err := claims.Validate(); err != nil {
		return "", time.Time{}, err
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(s.private)
	return token, expiry, err
}

func VerifyAccess(raw string) (Principal, error) {
	key, err := verificationKey()
	if err != nil {
		return Principal{}, err
	}
	claims := new(accessClaims)
	_, err = jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return key, nil }, jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		return Principal{}, err
	}
	return Principal{App: claims.Subject, Role: claims.Role, CustomerID: claims.Subject, AccountID: claims.Subject}, nil
}
