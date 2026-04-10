package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("not found")

// Repo provides database operations for auth entities.
type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

// --- Users ---

func (r *Repo) FindUserByID(ctx context.Context, id int64) (*User, error) {
	u := new(User)
	err := r.db.NewSelect().Model(u).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repo) FindUserByPhone(ctx context.Context, phone string) (*User, error) {
	u := new(User)
	err := r.db.NewSelect().Model(u).Where("phone = ?", phone).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repo) FindUserByWechatOpenID(ctx context.Context, openID string) (*User, error) {
	u := new(User)
	err := r.db.NewSelect().Model(u).Where("wechat_openid = ?", openID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repo) CreateUser(ctx context.Context, u *User) error {
	_, err := r.db.NewInsert().Model(u).Exec(ctx)
	return err
}

// --- SMS Codes ---

func (r *Repo) CreateSmsCode(ctx context.Context, sc *SmsCode) error {
	_, err := r.db.NewInsert().Model(sc).Exec(ctx)
	return err
}

// FindLatestValidSmsCode finds the newest unconsumed, unexpired code for the given phone+purpose.
func (r *Repo) FindLatestValidSmsCode(ctx context.Context, phone, purpose string) (*SmsCode, error) {
	sc := new(SmsCode)
	err := r.db.NewSelect().Model(sc).
		Where("phone = ?", phone).
		Where("purpose = ?", purpose).
		Where("consumed_at IS NULL").
		Where("expires_at > ?", time.Now()).
		OrderExpr("id DESC").
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sc, err
}

func (r *Repo) ConsumeSmsCode(ctx context.Context, id int64) error {
	now := time.Now()
	_, err := r.db.NewUpdate().Model((*SmsCode)(nil)).
		Set("consumed_at = ?", now).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// --- Sessions ---

func (r *Repo) CreateSession(ctx context.Context, s *Session) error {
	_, err := r.db.NewInsert().Model(s).Exec(ctx)
	return err
}

func (r *Repo) FindSessionByTokenHash(ctx context.Context, hash string) (*Session, error) {
	s := new(Session)
	err := r.db.NewSelect().Model(s).
		Where("refresh_token_hash = ?", hash).
		Where("expires_at > ?", time.Now()).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *Repo) DeleteSession(ctx context.Context, id int64) error {
	_, err := r.db.NewDelete().Model((*Session)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *Repo) DeleteSessionByTokenHash(ctx context.Context, hash string) error {
	_, err := r.db.NewDelete().Model((*Session)(nil)).Where("refresh_token_hash = ?", hash).Exec(ctx)
	return err
}
