package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

// LoginResult is returned by successful login/refresh operations.
type LoginResult struct {
	AccessToken  string
	RefreshToken string
	User         *User
}

// Service implements auth business logic.
type Service struct {
	repo       *Repo
	jwt        *JWTManager
	sms        sms.Provider
	wechat     wechat.Provider
	refreshTTL time.Duration
}

func NewService(repo *Repo, jwt *JWTManager, smsP sms.Provider, wxP wechat.Provider, refreshTTL time.Duration) *Service {
	return &Service{
		repo:       repo,
		jwt:        jwt,
		sms:        smsP,
		wechat:     wxP,
		refreshTTL: refreshTTL,
	}
}

func (s *Service) SendSmsCode(ctx context.Context, phone string) error {
	code, err := generateNumericCode(6)
	if err != nil {
		return fmt.Errorf("generate code: %w", err)
	}

	sc := &SmsCode{
		Phone:     phone,
		Code:      code,
		Purpose:   "login",
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	if err := s.repo.CreateSmsCode(ctx, sc); err != nil {
		return fmt.Errorf("save sms code: %w", err)
	}

	if err := s.sms.SendCode(ctx, phone, code); err != nil {
		return fmt.Errorf("send sms: %w", err)
	}
	return nil
}

func (s *Service) LoginBySms(ctx context.Context, phone, code, userAgent string) (*LoginResult, error) {
	sc, err := s.repo.FindLatestValidSmsCode(ctx, phone, "login")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("invalid or expired code")
		}
		return nil, err
	}
	if sc.Code != code {
		return nil, fmt.Errorf("invalid or expired code")
	}
	if err := s.repo.ConsumeSmsCode(ctx, sc.ID); err != nil {
		return nil, err
	}

	user, err := s.repo.FindUserByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		user = &User{
			Phone:    &phone,
			Nickname: maskPhone(phone),
		}
		if err := s.repo.CreateUser(ctx, user); err != nil {
			return nil, fmt.Errorf("create user: %w", err)
		}
	} else if err != nil {
		return nil, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) WechatQrCreate(ctx context.Context) (scene, qrURL string, err error) {
	return s.wechat.CreateQRScene(ctx)
}

// WechatQrPoll checks if the QR scene has been scanned. Returns nil LoginResult if not yet scanned.
func (s *Service) WechatQrPoll(ctx context.Context, scene, userAgent string) (*LoginResult, error) {
	info, scanned, err := s.wechat.CheckScanResult(ctx, scene)
	if err != nil {
		return nil, err
	}
	if !scanned {
		return nil, nil
	}

	user, err := s.repo.FindUserByWechatOpenID(ctx, info.OpenID)
	if errors.Is(err, ErrNotFound) {
		user = &User{
			WechatOpenID: &info.OpenID,
			Nickname:     info.Nickname,
			AvatarURL:    &info.Avatar,
		}
		if info.UnionID != "" {
			user.WechatUnionID = &info.UnionID
		}
		if err := s.repo.CreateUser(ctx, user); err != nil {
			return nil, fmt.Errorf("create user: %w", err)
		}
	} else if err != nil {
		return nil, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) WechatCallback(ctx context.Context, scene, openID string) error {
	return s.wechat.HandleCallback(ctx, scene, openID)
}

func (s *Service) RefreshToken(ctx context.Context, rawToken, userAgent string) (*LoginResult, error) {
	hash := HashRefreshToken(rawToken)
	sess, err := s.repo.FindSessionByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("invalid or expired refresh token")
		}
		return nil, err
	}

	// Delete old session (rotate refresh token).
	if err := s.repo.DeleteSession(ctx, sess.ID); err != nil {
		return nil, err
	}

	user, err := s.repo.FindUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	hash := HashRefreshToken(rawToken)
	return s.repo.DeleteSessionByTokenHash(ctx, hash)
}

func (s *Service) Me(ctx context.Context, userID int64) (*User, error) {
	return s.repo.FindUserByID(ctx, userID)
}

func (s *Service) issueTokens(ctx context.Context, user *User, userAgent string) (*LoginResult, error) {
	accessToken, err := s.jwt.GenerateAccessToken(user.ID, user.Role, user.Tier)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	rawRefresh, hashRefresh := GenerateRefreshToken()
	var ua *string
	if userAgent != "" {
		ua = &userAgent
	}
	sess := &Session{
		UserID:           user.ID,
		RefreshTokenHash: hashRefresh,
		UserAgent:        ua,
		ExpiresAt:        time.Now().Add(s.refreshTTL),
	}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return &LoginResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		User:         user,
	}, nil
}

func generateNumericCode(length int) (string, error) {
	result := make([]byte, length)
	for i := range result {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		result[i] = '0' + byte(n.Int64())
	}
	return string(result), nil
}

func maskPhone(phone string) string {
	if len(phone) <= 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}
