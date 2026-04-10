package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func testService(t *testing.T) (*auth.Service, *sms.MockProvider, *wechat.MockProvider) {
	t.Helper()
	bunDB := setupTestDB(t) // from repo_test.go (same package)

	repo := auth.NewRepo(bunDB)
	jwtMgr := auth.NewJWTManager(testSecret, 1*time.Hour)
	smsP := sms.NewMockProvider()
	wxP := wechat.NewMockProvider()

	svc := auth.NewService(repo, jwtMgr, smsP, wxP, 30*24*time.Hour)
	return svc, smsP, wxP
}

func TestService_SendSmsCode(t *testing.T) {
	svc, smsP, _ := testService(t)

	err := svc.SendSmsCode(context.Background(), "13800139999")
	require.NoError(t, err)

	phone, code := smsP.LastCode()
	require.Equal(t, "13800139999", phone)
	require.Len(t, code, 6)
}

func TestService_LoginBySms_NewUser(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800140000"))
	_, code := smsP.LastCode()

	result, err := svc.LoginBySms(ctx, "13800140000", code, "")
	require.NoError(t, err)
	require.NotEmpty(t, result.AccessToken)
	require.NotEmpty(t, result.RefreshToken)
	require.Equal(t, "user", result.User.Role)
	require.Equal(t, "free", result.User.Tier)
}

func TestService_LoginBySms_ExistingUser(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	// First login creates user.
	require.NoError(t, svc.SendSmsCode(ctx, "13800141111"))
	_, code := smsP.LastCode()
	first, _ := svc.LoginBySms(ctx, "13800141111", code, "")

	// Second login finds existing user.
	require.NoError(t, svc.SendSmsCode(ctx, "13800141111"))
	_, code = smsP.LastCode()
	second, err := svc.LoginBySms(ctx, "13800141111", code, "")
	require.NoError(t, err)
	require.Equal(t, first.User.ID, second.User.ID)
}

func TestService_LoginBySms_WrongCode(t *testing.T) {
	svc, _, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800142222"))

	_, err := svc.LoginBySms(ctx, "13800142222", "000000", "")
	require.Error(t, err)
}

func TestService_WechatQrFlow(t *testing.T) {
	svc, _, wxP := testService(t)
	ctx := context.Background()

	scene, url, err := svc.WechatQrCreate(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, scene)
	require.NotEmpty(t, url)

	// Not scanned yet.
	result, err := svc.WechatQrPoll(ctx, scene, "")
	require.NoError(t, err)
	require.Nil(t, result)

	// Simulate scan.
	wxP.SimulateScan(scene, "wx-openid-001")

	result, err = svc.WechatQrPoll(ctx, scene, "")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotEmpty(t, result.AccessToken)
}

func TestService_RefreshToken(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800150000"))
	_, code := smsP.LastCode()
	login, _ := svc.LoginBySms(ctx, "13800150000", code, "")

	result, err := svc.RefreshToken(ctx, login.RefreshToken, "")
	require.NoError(t, err)
	require.NotEmpty(t, result.AccessToken)
	require.NotEqual(t, login.AccessToken, result.AccessToken)
	require.NotEqual(t, login.RefreshToken, result.RefreshToken)
}

func TestService_RefreshToken_Invalid(t *testing.T) {
	svc, _, _ := testService(t)

	_, err := svc.RefreshToken(context.Background(), "bogus-token", "")
	require.Error(t, err)
}

func TestService_Logout(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800160000"))
	_, code := smsP.LastCode()
	login, _ := svc.LoginBySms(ctx, "13800160000", code, "")

	require.NoError(t, svc.Logout(ctx, login.RefreshToken))

	// Refresh should fail after logout.
	_, err := svc.RefreshToken(ctx, login.RefreshToken, "")
	require.Error(t, err)
}

func TestService_Me(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800170000"))
	_, code := smsP.LastCode()
	login, _ := svc.LoginBySms(ctx, "13800170000", code, "")

	user, err := svc.Me(ctx, login.User.ID)
	require.NoError(t, err)
	require.Equal(t, login.User.ID, user.ID)
}
