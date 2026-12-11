package models

import "time"

// AdminUser mirrors admin_users. PasswordHash is never serialised: the struct
// is returned straight out of GET /admin/auth/me, so the json tag is the last
// line of defence against leaking a hash.
type AdminUser struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	PasswordHash string     `json:"-"`
	Name         string     `json:"name"`
	Role         string     `json:"role"`
	IsActive     bool       `json:"isActive"`
	LastLoginAt  *time.Time `json:"lastLoginAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// RefreshToken mirrors refresh_tokens. The raw token never appears here —
// only the SHA-256 hash that was stored, so a leak of this struct is as
// useless as a leak of the table.
type RefreshToken struct {
	ID          string     `json:"-"`
	AdminUserID string     `json:"-"`
	TokenHash   string     `json:"-"`
	UserAgent   *string    `json:"-"`
	IP          *string    `json:"-"`
	ExpiresAt   time.Time  `json:"-"`
	RevokedAt   *time.Time `json:"-"`
	CreatedAt   time.Time  `json:"-"`
}

// Revoked reports whether this token may no longer be exchanged. A revoked
// token presented at /admin/auth/refresh is the reuse signal that logs the
// whole family out.
func (t RefreshToken) Revoked() bool { return t.RevokedAt != nil }

func (t RefreshToken) Expired(now time.Time) bool { return now.After(t.ExpiresAt) }
