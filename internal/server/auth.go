package server

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
)

type authHandler struct {
	tarotv1.UnimplementedAuthServiceServer
	svc *auth.Service
}

func newAuthHandler(svc *auth.Service) *authHandler {
	return &authHandler{svc: svc}
}

func (h *authHandler) SendSmsCode(ctx context.Context, req *tarotv1.SendSmsCodeRequest) (*tarotv1.SendSmsCodeResponse, error) {
	if req.GetPhone() == "" {
		return nil, status.Error(codes.InvalidArgument, "phone is required")
	}
	if err := h.svc.SendSmsCode(ctx, req.GetPhone()); err != nil {
		return nil, status.Errorf(codes.Internal, "send sms: %v", err)
	}
	return &tarotv1.SendSmsCodeResponse{}, nil
}

func (h *authHandler) LoginBySms(ctx context.Context, req *tarotv1.LoginBySmsRequest) (*tarotv1.LoginResponse, error) {
	if req.GetPhone() == "" || req.GetCode() == "" {
		return nil, status.Error(codes.InvalidArgument, "phone and code are required")
	}
	result, err := h.svc.LoginBySms(ctx, req.GetPhone(), req.GetCode(), "")
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}
	return toLoginResponse(result), nil
}

func (h *authHandler) WechatQrCreate(ctx context.Context, _ *tarotv1.WechatQrCreateRequest) (*tarotv1.WechatQrCreateResponse, error) {
	scene, url, err := h.svc.WechatQrCreate(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.WechatQrCreateResponse{Scene: scene, QrUrl: url}, nil
}

func (h *authHandler) WechatQrPoll(ctx context.Context, req *tarotv1.WechatQrPollRequest) (*tarotv1.WechatQrPollResponse, error) {
	if req.GetScene() == "" {
		return nil, status.Error(codes.InvalidArgument, "scene is required")
	}
	result, err := h.svc.WechatQrPoll(ctx, req.GetScene(), "")
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if result == nil {
		return &tarotv1.WechatQrPollResponse{Scanned: false}, nil
	}
	return &tarotv1.WechatQrPollResponse{
		Scanned: true,
		Login:   toLoginResponse(result),
	}, nil
}

func (h *authHandler) WechatCallback(ctx context.Context, req *tarotv1.WechatCallbackRequest) (*tarotv1.WechatCallbackResponse, error) {
	if req.GetScene() == "" || req.GetOpenId() == "" {
		return nil, status.Error(codes.InvalidArgument, "scene and open_id are required")
	}
	if err := h.svc.WechatCallback(ctx, req.GetScene(), req.GetOpenId()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.WechatCallbackResponse{}, nil
}

func (h *authHandler) RefreshToken(ctx context.Context, req *tarotv1.RefreshTokenRequest) (*tarotv1.LoginResponse, error) {
	if req.GetRefreshToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token is required")
	}
	result, err := h.svc.RefreshToken(ctx, req.GetRefreshToken(), "")
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}
	return toLoginResponse(result), nil
}

func (h *authHandler) Logout(ctx context.Context, req *tarotv1.LogoutRequest) (*tarotv1.LogoutResponse, error) {
	if req.GetRefreshToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token is required")
	}
	if err := h.svc.Logout(ctx, req.GetRefreshToken()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.LogoutResponse{}, nil
}

func (h *authHandler) Me(ctx context.Context, _ *tarotv1.MeRequest) (*tarotv1.UserProfile, error) {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.IsAnonymous {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	user, err := h.svc.Me(ctx, uc.UserID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toUserProfile(user), nil
}

func toLoginResponse(r *auth.LoginResult) *tarotv1.LoginResponse {
	return &tarotv1.LoginResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		User:         toUserProfile(r.User),
	}
}

func maskPhone(phone string) string {
	if len(phone) <= 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

func toUserProfile(u *auth.User) *tarotv1.UserProfile {
	p := &tarotv1.UserProfile{
		Id:       u.ID,
		Nickname: u.Nickname,
		Role:     u.Role,
		Tier:     u.Tier,
	}
	if u.AvatarURL != nil {
		p.AvatarUrl = *u.AvatarURL
	}
	if u.Phone != nil {
		p.Phone = maskPhone(*u.Phone)
	}
	if u.PaidUntil != nil {
		p.PaidUntil = u.PaidUntil.Format(time.RFC3339)
	}
	return p
}
