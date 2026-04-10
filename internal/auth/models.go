// Package auth implements authentication and user management.
package auth

import (
	"time"

	"github.com/uptrace/bun"
)

type User struct {
	bun.BaseModel `bun:"table:users,alias:u"`

	ID            int64      `bun:"id,pk,autoincrement"`
	Phone         *string    `bun:"phone"`
	WechatOpenID  *string    `bun:"wechat_openid"`
	WechatUnionID *string    `bun:"wechat_unionid"`
	Nickname      string     `bun:"nickname,notnull"`
	AvatarURL     *string    `bun:"avatar_url"`
	Role          string     `bun:"role,notnull,default:'user'"`
	Tier          string     `bun:"tier,notnull,default:'free'"`
	PaidUntil     *time.Time `bun:"paid_until"`
	Status        string     `bun:"status,notnull,default:'active'"`
	CreatedAt     time.Time  `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt     time.Time  `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

type SmsCode struct {
	bun.BaseModel `bun:"table:sms_codes,alias:sc"`

	ID         int64      `bun:"id,pk,autoincrement"`
	Phone      string     `bun:"phone,notnull"`
	Code       string     `bun:"code,notnull"`
	Purpose    string     `bun:"purpose,notnull"`
	ExpiresAt  time.Time  `bun:"expires_at,notnull"`
	ConsumedAt *time.Time `bun:"consumed_at"`
	CreatedAt  time.Time  `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}

type Session struct {
	bun.BaseModel `bun:"table:sessions,alias:s"`

	ID               int64     `bun:"id,pk,autoincrement"`
	UserID           int64     `bun:"user_id,notnull"`
	RefreshTokenHash string    `bun:"refresh_token_hash,notnull"`
	UserAgent        *string   `bun:"user_agent"`
	ExpiresAt        time.Time `bun:"expires_at,notnull"`
	CreatedAt        time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}
