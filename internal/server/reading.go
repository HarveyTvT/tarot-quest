package server

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/reading"
)

type readingHandler struct {
	tarotv1.UnimplementedReadingServiceServer
	svc *reading.Service
}

func newReadingHandler(svc *reading.Service) *readingHandler {
	return &readingHandler{svc: svc}
}

func (h *readingHandler) CreateReading(ctx context.Context, req *tarotv1.CreateReadingRequest) (*tarotv1.CreateReadingResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}
	if req.GetPersonaId() == 0 || req.GetSpreadId() == 0 || req.GetQuestion() == "" {
		return nil, status.Error(codes.InvalidArgument, "persona_id, spread_id, and question are required")
	}
	result, err := h.svc.CreateReading(ctx, uc, req.GetPersonaId(), req.GetSpreadId(), req.GetDeckId(), req.GetQuestion())
	if err != nil {
		return nil, mapReadingError(err)
	}
	cards := make([]*tarotv1.DrawnCardInfo, len(result.Cards))
	for i, c := range result.Cards {
		cards[i] = &tarotv1.DrawnCardInfo{
			PositionIndex: int32(c.PositionIndex),
			Card:          toCardInfo(c.Card),
			Reversed:      c.Reversed,
		}
	}
	return &tarotv1.CreateReadingResponse{ReadingId: result.ReadingID, Cards: cards}, nil
}

// StreamInterpretation is a server-streaming RPC. Note the different signature:
// it receives (req, stream) instead of (ctx, req) and returns error.
func (h *readingHandler) StreamInterpretation(req *tarotv1.StreamInterpretationRequest, stream tarotv1.ReadingService_StreamInterpretationServer) error {
	ctx := stream.Context()
	uc := auth.FromContext(ctx)
	if uc == nil {
		return status.Error(codes.Unauthenticated, "no user context")
	}
	if req.GetReadingId() == 0 {
		return status.Error(codes.InvalidArgument, "reading_id is required")
	}
	err := h.svc.StreamInterpretation(ctx, uc, req.GetReadingId(), func(chunk reading.StreamChunk) error {
		return stream.Send(toInterpretationChunk(chunk))
	})
	if err != nil {
		return mapReadingError(err)
	}
	return nil
}

func (h *readingHandler) StreamFollowUp(req *tarotv1.StreamFollowUpRequest, stream tarotv1.ReadingService_StreamFollowUpServer) error {
	ctx := stream.Context()
	uc := auth.FromContext(ctx)
	if uc == nil {
		return status.Error(codes.Unauthenticated, "no user context")
	}
	if req.GetReadingId() == 0 || req.GetQuestion() == "" {
		return status.Error(codes.InvalidArgument, "reading_id and question are required")
	}
	err := h.svc.StreamFollowUp(ctx, uc, req.GetReadingId(), req.GetQuestion(), func(chunk reading.StreamChunk) error {
		return stream.Send(toInterpretationChunk(chunk))
	})
	if err != nil {
		return mapReadingError(err)
	}
	return nil
}

func (h *readingHandler) GetReading(ctx context.Context, req *tarotv1.GetReadingRequest) (*tarotv1.ReadingDetail, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}
	result, err := h.svc.GetReading(ctx, uc, req.GetReadingId())
	if err != nil {
		return nil, mapReadingError(err)
	}
	cards := make([]*tarotv1.DrawnCardInfo, len(result.Cards))
	for i, c := range result.Cards {
		cards[i] = &tarotv1.DrawnCardInfo{
			PositionIndex: int32(c.PositionIndex),
			Card:          toCardInfo(c.Card),
			Reversed:      c.Reversed,
		}
	}
	msgs := make([]*tarotv1.MessageInfo, len(result.Messages))
	for i, m := range result.Messages {
		mi := &tarotv1.MessageInfo{
			Id:        m.Message.ID,
			Role:      m.Message.Role,
			Content:   m.Message.Content,
			AudioUrl:  m.AudioURL,
			CreatedAt: m.Message.CreatedAt.Format(time.RFC3339),
		}
		if m.Message.AudioDurationMs != nil {
			mi.AudioDurationMs = int32(*m.Message.AudioDurationMs)
		}
		if m.Message.AudioError != nil {
			mi.AudioError = *m.Message.AudioError
		}
		msgs[i] = mi
	}
	rd := result.Reading
	return &tarotv1.ReadingDetail{
		Id: rd.ID, PersonaId: rd.PersonaID, DeckId: rd.DeckID, SpreadId: rd.SpreadID,
		Question: rd.Question, Status: rd.Status, FollowUpCount: int32(rd.FollowUpCount),
		StartedAt: rd.StartedAt.Format(time.RFC3339), Cards: cards, Messages: msgs,
	}, nil
}

func (h *readingHandler) ListMyReadings(ctx context.Context, req *tarotv1.ListMyReadingsRequest) (*tarotv1.ListMyReadingsResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.IsAnonymous {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	readings, err := h.svc.ListMyReadings(ctx, uc.UserID, int(req.GetLimit()), int(req.GetOffset()))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.ReadingSummary, len(readings))
	for i, rd := range readings {
		out[i] = &tarotv1.ReadingSummary{
			Id: rd.ID, PersonaId: rd.PersonaID, Question: rd.Question,
			Status: rd.Status, FollowUpCount: int32(rd.FollowUpCount),
			StartedAt: rd.StartedAt.Format(time.RFC3339),
		}
	}
	return &tarotv1.ListMyReadingsResponse{Readings: out}, nil
}

func (h *readingHandler) ClaimAnonymousReadings(ctx context.Context, req *tarotv1.ClaimAnonymousReadingsRequest) (*tarotv1.ClaimAnonymousReadingsResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.IsAnonymous {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	if req.GetAnonSessionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "anon_session_id is required")
	}
	count, err := h.svc.ClaimAnonymousReadings(ctx, uc.UserID, req.GetAnonSessionId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.ClaimAnonymousReadingsResponse{ClaimedCount: count}, nil
}

func (h *readingHandler) CloseReading(ctx context.Context, req *tarotv1.CloseReadingRequest) (*tarotv1.CloseReadingResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}
	if err := h.svc.CloseReading(ctx, uc, req.GetReadingId()); err != nil {
		return nil, mapReadingError(err)
	}
	return &tarotv1.CloseReadingResponse{}, nil
}

func (h *readingHandler) RegenerateMessageAudio(ctx context.Context, req *tarotv1.RegenerateMessageAudioRequest) (*tarotv1.RegenerateMessageAudioResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}
	result, err := h.svc.RegenerateMessageAudio(ctx, uc, req.GetReadingId(), req.GetMessageId())
	if err != nil {
		return nil, mapReadingError(err)
	}
	return &tarotv1.RegenerateMessageAudioResponse{
		AudioUrl: result.AudioURL, AudioDurationMs: int32(result.AudioDurationMs), AudioError: result.AudioError,
	}, nil
}

func toInterpretationChunk(c reading.StreamChunk) *tarotv1.InterpretationChunk {
	return &tarotv1.InterpretationChunk{
		Delta: c.Delta, Done: c.Done, MessageId: c.MessageID,
		AudioUrl: c.AudioURL, AudioDurationMs: int32(c.AudioDurationMs), AudioError: c.AudioError,
	}
}

func mapReadingError(err error) error {
	msg := err.Error()
	switch {
	case msg == "TAROT_SUBSCRIPTION_REQUIRED" || msg == "TAROT_SPREAD_TIER_REQUIRED":
		return status.Error(codes.FailedPrecondition, msg)
	case msg == "TAROT_LOGIN_REQUIRED":
		return status.Error(codes.PermissionDenied, msg)
	case msg == "TAROT_QUOTA_EXCEEDED":
		return status.Error(codes.ResourceExhausted, msg)
	case msg == "reading not found" || msg == "message not found":
		return status.Error(codes.NotFound, msg)
	case msg == "reading already interpreted":
		return status.Error(codes.FailedPrecondition, msg)
	default:
		return status.Errorf(codes.Internal, "%v", err)
	}
}
