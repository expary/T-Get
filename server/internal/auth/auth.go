package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	UserContextKey    = "authUser"
	issuer            = "t-get"
	dummyPasswordHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	errInvalidToken       = errors.New("invalid token")
)

type Claims struct {
	UserID   int64  `json:"userId"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

type Service struct {
	secret   []byte
	tokenTTL time.Duration
	users    *Repository
}

func New(secret string, tokenTTL time.Duration, users *Repository) *Service {
	return &Service{secret: []byte(secret), tokenTTL: tokenTTL, users: users}
}

func (s *Service) EnsureAdmin(ctx context.Context, username, password string) error {
	count, err := s.users.Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if len(password) > 72 {
		return fmt.Errorf("admin password cannot exceed 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}
	// ponytail: bootstrap assumes one process; use a dedicated seed job before running multiple replicas.
	return s.users.Create(ctx, &User{
		Username:     username,
		PasswordHash: string(hash),
		DisplayName:  "管理员",
		Status:       1,
	})
}

func (s *Service) Authenticate(ctx context.Context, username, password string) (*User, error) {
	if len(password) > 72 {
		return nil, ErrInvalidCredentials
	}
	user, err := s.users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return nil, err
	}
	hash := dummyPasswordHash
	if user != nil {
		hash = user.PasswordHash
	}
	passwordErr := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if user != nil && passwordErr != nil && !errors.Is(passwordErr, bcrypt.ErrMismatchedHashAndPassword) {
		return nil, fmt.Errorf("compare password hash: %w", passwordErr)
	}
	if user == nil || user.Status != 1 || passwordErr != nil {
		return nil, ErrInvalidCredentials
	}
	return user, nil
}

func (s *Service) GetActiveUser(ctx context.Context, id int64) (*User, error) {
	return s.users.GetActiveByID(ctx, id)
}

func (s *Service) Ping(ctx context.Context) error {
	return s.users.Ping(ctx)
}

func (s *Service) Issue(user *User) (string, time.Time, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(s.tokenTTL)
	claims := Claims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   strconv.FormatInt(user.ID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	return token, expiresAt, err
}

func (s *Service) Parse(raw string) (*Claims, error) {
	if raw == "" || len(raw) > 4096 {
		return nil, errInvalidToken
	}
	claims := new(Claims)
	token, err := jwt.ParseWithClaims(
		raw,
		claims,
		func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	if err != nil || !token.Valid || claims.UserID < 1 || claims.Subject != strconv.FormatInt(claims.UserID, 10) || claims.Username == "" || claims.Role != "admin" {
		return nil, errInvalidToken
	}
	return claims, nil
}
