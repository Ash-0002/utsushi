package service

// Token minting and verification: the JWT access token and the opaque
// refresh token. Separated from auth_service.go so the login, rotation and
// reuse-detection rules read without the cryptographic plumbing in between.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Ash-0002/utsushi/backend/internal/models"
)

// accessClaims is the JWT payload: sub, role, iat, exp and nothing else. No
// name, no email — a token is an identifier, not a profile.
type accessClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// parseAccessToken verifies an access token and returns its subject.
//
// The algorithm is pinned to HS256 and an expiry is required. Both are
// explicit because the defaults are not safe: a library that accepts any
// algorithm accepts "none", and a token without an exp never expires.
func parseAccessToken(secret []byte, raw string) (string, error) {
	var claims accessClaims
	token, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", err
	}
	if !token.Valid || claims.Subject == "" {
		return "", errors.New("access token carries no subject")
	}
	return claims.Subject, nil
}

func (s *AuthService) signAccessToken(user *models.AdminUser) (string, time.Time, error) {
	now := time.Now()
	exp := now.Add(s.accessTTL)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	})
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, exp, nil
}

// newRefreshToken returns the raw token and the row to store. Only the row is
// persisted, and it holds a hash: a dump of refresh_tokens hands over no
// usable session.
func (s *AuthService) newRefreshToken(userID, userAgent, ip string) (string, *models.RefreshToken, error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("read random bytes: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)

	return raw, &models.RefreshToken{
		AdminUserID: userID,
		TokenHash:   hashToken(raw),
		UserAgent:   trimmedPtr(userAgent, 300),
		IP:          trimmedPtr(ip, 64),
		ExpiresAt:   time.Now().Add(s.refreshTTL),
	}, nil
}

// hashToken is SHA-256 and not bcrypt on purpose. The input is 256 bits of
// CSPRNG output, so there is no dictionary to slow down, and the refresh path
// must stay cheap enough to run on every page load.
func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func trimmedPtr(s string, max int) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if len(s) > max {
		s = s[:max]
	}
	return &s
}
