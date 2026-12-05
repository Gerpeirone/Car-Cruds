package business

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

var (
	ErrAccountInput = errors.New("invalid account input")
	ErrAccountAuth  = errors.New("invalid account credentials")
)

type Account struct {
	ID        string `json:"id"`
	DNI       string `json:"dni,omitempty"`
	Phone     string `json:"phone,omitempty"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Role      string `json:"role"`
}

type AccountStore interface {
	InsertAccount(context.Context, Account, string) error
	AccountByEmail(context.Context, string) (Account, string, error)
	InsertSession(context.Context, string, []byte, time.Time) error
	AccountByID(context.Context, string) (Account, error)
	RotateSession(context.Context, []byte, []byte) (Account, time.Time, error)
	DeleteSession(context.Context, []byte) error
}

type Accounts struct {
	Store AccountStore
	TTL   time.Duration
}

func NormalizeEmail(value string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(email)
	domain := email[strings.LastIndexByte(email, '@')+1:]
	return email, err == nil && len(email) <= 254 && address.Address == email && strings.Contains(domain, ".")
}

func validName(value string) bool {
	return utf8.RuneCountInString(value) >= 2 && utf8.RuneCountInString(value) <= 80 && strings.IndexFunc(value, unicode.IsControl) == -1
}

type Registration struct {
	FirstName    string `json:"firstName"`
	LastName     string `json:"lastName"`
	DNI          string `json:"dni"`
	Phone        string `json:"phone"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	Confirmation string `json:"passwordConfirmation"`
}

type FieldIssue struct {
	Field, Message string
	Duplicate      bool
}

func (e *FieldIssue) Error() string { return e.Message }

var dniPattern = regexp.MustCompile("^[0-9]{7,8}$")
var phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

func (s Accounts) Register(ctx context.Context, in Registration) (Account, error) {
	email, valid := NormalizeEmail(in.Email)
	a := Account{ID: uuid.NewString(), FirstName: strings.TrimSpace(in.FirstName), LastName: strings.TrimSpace(in.LastName), Email: email, Role: "client", DNI: strings.TrimSpace(in.DNI), Phone: strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(in.Phone))}
	p := in.Password
	switch {
	case !validName(a.FirstName):
		return Account{}, &FieldIssue{"firstName", "Ingresá un nombre de 2 a 80 caracteres.", false}
	case !validName(a.LastName):
		return Account{}, &FieldIssue{"lastName", "Ingresá un apellido de 2 a 80 caracteres.", false}
	case !dniPattern.MatchString(a.DNI):
		return Account{}, &FieldIssue{"dni", "Ingresá 7 u 8 dígitos.", false}
	case !valid:
		return Account{}, &FieldIssue{"email", "Ingresá un correo válido.", false}
	case !phonePattern.MatchString(a.Phone):
		return Account{}, &FieldIssue{"phone", "Ingresá entre 8 y 15 dígitos, con prefijo internacional opcional.", false}
	case utf8.RuneCountInString(p) < 8 || len(p) > 1024 || strings.IndexFunc(p, unicode.IsUpper) < 0 || strings.IndexFunc(p, unicode.IsLower) < 0 || strings.IndexAny(p, "0123456789") < 0 || strings.IndexFunc(p, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }) < 0:
		return Account{}, &FieldIssue{"password", "Usá al menos 8 caracteres, mayúscula, minúscula, número y símbolo.", false}
	case p != in.Confirmation:
		return Account{}, &FieldIssue{"passwordConfirmation", "Las contraseñas no coinciden.", false}
	}
	hash, err := hashPassword(p)
	if err != nil {
		return Account{}, err
	}
	if err = s.Store.InsertAccount(ctx, a, hash); err != nil {
		return Account{}, err
	}
	return a, nil
}
func (s Accounts) Login(ctx context.Context, email, password string) (Account, string, time.Time, error) {
	email, valid := NormalizeEmail(email)
	if !valid || password == "" || len(password) > 1024 {
		return Account{}, "", time.Time{}, ErrAccountAuth
	}
	account, hash, err := s.Store.AccountByEmail(ctx, email)
	if err != nil && !errors.Is(err, ErrAccountAuth) {
		return Account{}, "", time.Time{}, err
	}
	if errors.Is(err, ErrAccountAuth) {
		// Match the work of verifying an existing account.
		hash = dummyPasswordHash
	}
	if !verifyPassword(password, hash) || err != nil {
		return Account{}, "", time.Time{}, ErrAccountAuth
	}
	return s.StartSession(ctx, account)
}

func newRefresh() (string, []byte) {
	token := make([]byte, 32)
	rand.Read(token)
	digest := sha256.Sum256(token)
	return hex.EncodeToString(token), digest[:]
}

func (s Accounts) StartSession(ctx context.Context, account Account) (Account, string, time.Time, error) {
	value, digest := newRefresh()
	expires := time.Now().UTC().Add(s.TTL).Truncate(time.Second)
	err := s.Store.InsertSession(ctx, account.ID, digest, expires)
	return account, value, expires, err
}

func (s Accounts) Refresh(ctx context.Context, token string) (Account, string, time.Time, error) {
	old, err := sessionDigest(token)
	if err != nil {
		return Account{}, "", time.Time{}, err
	}
	value, digest := newRefresh()
	account, expires, err := s.Store.RotateSession(ctx, old, digest)
	return account, value, expires, err
}

func sessionDigest(value string) ([]byte, error) {
	if len(value) != 64 {
		return nil, ErrAccountAuth
	}
	token, err := hex.DecodeString(value)
	if err != nil {
		return nil, ErrAccountAuth
	}
	digest := sha256.Sum256(token)
	return digest[:], nil
}

func (s Accounts) Logout(ctx context.Context, token string) error {
	digest, err := sessionDigest(token)
	if err != nil {
		return nil
	}
	return s.Store.DeleteSession(ctx, digest)
}

const passwordPrefix = "$argon2id$v=19$m=19456,t=2,p=1$"
const dummyPasswordHash = passwordPrefix + "AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func derivePassword(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return passwordPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(derivePassword(password, salt)), nil
}

func verifyPassword(password, stored string) bool {
	body, ok := strings.CutPrefix(stored, passwordPrefix)
	if !ok {
		return false
	}
	saltText, hashText, ok := strings.Cut(body, "$")
	if !ok {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltText)
	hash, hashErr := base64.RawStdEncoding.DecodeString(hashText)
	return saltErr == nil && hashErr == nil && len(salt) == 16 && len(hash) == 32 &&
		subtle.ConstantTimeCompare(derivePassword(password, salt), hash) == 1
}
