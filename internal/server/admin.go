package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

type adminHandler struct {
	tarotv1.UnimplementedAdminServiceServer
	personaRepo *persona.Repo
	deckRepo    *deck.Repo
	llmRegistry *llm.Registry
	ttsRegistry *tts.Registry
}

func newAdminHandler(pr *persona.Repo, dr *deck.Repo, lr *llm.Registry, tr *tts.Registry) *adminHandler {
	return &adminHandler{personaRepo: pr, deckRepo: dr, llmRegistry: lr, ttsRegistry: tr}
}

func requireAdmin(ctx context.Context) error {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.Role != "admin" {
		return status.Error(codes.PermissionDenied, "admin role required")
	}
	return nil
}

// ── Persona RPCs ──────────────────────────────────────────────────────────────

func (h *adminHandler) AdminListPersonas(ctx context.Context, _ *tarotv1.AdminListPersonasRequest) (*tarotv1.AdminListPersonasResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	personas, err := h.personaRepo.ListAll(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.PersonaFull, len(personas))
	for i, p := range personas {
		out[i] = toPersonaFull(&p)
	}
	return &tarotv1.AdminListPersonasResponse{Personas: out}, nil
}

func (h *adminHandler) AdminCreatePersona(ctx context.Context, req *tarotv1.AdminCreatePersonaRequest) (*tarotv1.PersonaFull, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetSlug() == "" || req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug and name are required")
	}
	p := &persona.Persona{
		Slug:            req.GetSlug(),
		Name:            req.GetName(),
		Tier:            req.GetTier(),
		SystemPrompt:    req.GetSystemPrompt(),
		LLMProviderName: req.GetLlmProviderName(),
		LLMModel:        req.GetLlmModel(),
		LLMTemperature:  req.GetLlmTemperature(),
		LLMMaxTokens:    int(req.GetLlmMaxTokens()),
		TTSProviderName: req.GetTtsProviderName(),
		TTSVoiceID:      req.GetTtsVoiceId(),
		TTSSpeed:        req.GetTtsSpeed(),
		DefaultDeckID:   req.GetDefaultDeckId(),
		SortOrder:       int(req.GetSortOrder()),
	}
	if v := req.GetAvatarUrl(); v != "" {
		p.AvatarURL = &v
	}
	if v := req.GetTagline(); v != "" {
		p.Tagline = &v
	}
	if v := req.GetDescription(); v != "" {
		p.Description = &v
	}
	if err := h.personaRepo.Create(ctx, p); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaFull(p), nil
}

func (h *adminHandler) AdminUpdatePersona(ctx context.Context, req *tarotv1.AdminUpdatePersonaRequest) (*tarotv1.PersonaFull, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	p, err := h.personaRepo.FindByID(ctx, req.GetId())
	if err != nil {
		if err == persona.ErrNotFound {
			return nil, status.Error(codes.NotFound, "persona not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if v := req.GetSlug(); v != "" {
		p.Slug = v
	}
	if v := req.GetName(); v != "" {
		p.Name = v
	}
	if v := req.GetAvatarUrl(); v != "" {
		p.AvatarURL = &v
	}
	if v := req.GetTagline(); v != "" {
		p.Tagline = &v
	}
	if v := req.GetDescription(); v != "" {
		p.Description = &v
	}
	if v := req.GetTier(); v != "" {
		p.Tier = v
	}
	if v := req.GetSystemPrompt(); v != "" {
		p.SystemPrompt = v
	}
	if v := req.GetLlmProviderName(); v != "" {
		p.LLMProviderName = v
	}
	if v := req.GetLlmModel(); v != "" {
		p.LLMModel = v
	}
	if v := req.GetLlmTemperature(); v != 0 {
		p.LLMTemperature = v
	}
	p.LLMMaxTokens = int(req.GetLlmMaxTokens())
	if v := req.GetTtsProviderName(); v != "" {
		p.TTSProviderName = v
	}
	if v := req.GetTtsVoiceId(); v != "" {
		p.TTSVoiceID = v
	}
	if v := req.GetTtsSpeed(); v != 0 {
		p.TTSSpeed = v
	}
	if v := req.GetDefaultDeckId(); v != 0 {
		p.DefaultDeckID = v
	}
	p.SortOrder = int(req.GetSortOrder())
	if err := h.personaRepo.Update(ctx, p); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaFull(p), nil
}

func (h *adminHandler) AdminDeletePersona(ctx context.Context, req *tarotv1.AdminDeletePersonaRequest) (*tarotv1.AdminDeletePersonaResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := h.personaRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.AdminDeletePersonaResponse{}, nil
}

func (h *adminHandler) AdminPublishPersona(ctx context.Context, req *tarotv1.AdminPublishPersonaRequest) (*tarotv1.PersonaFull, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := h.personaRepo.SetPublished(ctx, req.GetId(), req.GetPublished()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	p, err := h.personaRepo.FindByID(ctx, req.GetId())
	if err != nil {
		if err == persona.ErrNotFound {
			return nil, status.Error(codes.NotFound, "persona not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaFull(p), nil
}

// ── Deck RPCs ─────────────────────────────────────────────────────────────────

func (h *adminHandler) AdminListDecks(ctx context.Context, _ *tarotv1.AdminListDecksRequest) (*tarotv1.AdminListDecksResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	decks, err := h.deckRepo.ListDecks(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.DeckSummary, len(decks))
	for i, d := range decks {
		out[i] = toDeckSummary(&d)
	}
	return &tarotv1.AdminListDecksResponse{Decks: out}, nil
}

func (h *adminHandler) AdminCreateDeck(ctx context.Context, req *tarotv1.AdminCreateDeckRequest) (*tarotv1.DeckSummary, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetSlug() == "" || req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug and name are required")
	}
	d := &deck.Deck{
		Name:      req.GetName(),
		Slug:      req.GetSlug(),
		IsDefault: req.GetIsDefault(),
	}
	if v := req.GetDescription(); v != "" {
		d.Description = &v
	}
	if v := req.GetCoverUrl(); v != "" {
		d.CoverURL = &v
	}
	if err := h.deckRepo.CreateDeck(ctx, d); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toDeckSummary(d), nil
}

func (h *adminHandler) AdminUpdateDeck(ctx context.Context, req *tarotv1.AdminUpdateDeckRequest) (*tarotv1.DeckSummary, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	d, err := h.deckRepo.FindDeckByID(ctx, req.GetId())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "deck not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if v := req.GetName(); v != "" {
		d.Name = v
	}
	if v := req.GetSlug(); v != "" {
		d.Slug = v
	}
	if v := req.GetDescription(); v != "" {
		d.Description = &v
	}
	if v := req.GetCoverUrl(); v != "" {
		d.CoverURL = &v
	}
	d.IsDefault = req.GetIsDefault()
	if err := h.deckRepo.UpdateDeck(ctx, d); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toDeckSummary(d), nil
}

// ── Card RPC ──────────────────────────────────────────────────────────────────

func (h *adminHandler) AdminUpdateCard(ctx context.Context, req *tarotv1.AdminUpdateCardRequest) (*tarotv1.CardInfo, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	c, err := h.deckRepo.FindCardByID(ctx, req.GetId())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "card not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if v := req.GetName(); v != "" {
		c.Name = v
	}
	if v := req.GetImageUrl(); v != "" {
		c.ImageURL = v
	}
	if v := req.GetKeywordsUpright(); v != "" {
		c.KeywordsUpright = v
	}
	if v := req.GetKeywordsReversed(); v != "" {
		c.KeywordsReversed = v
	}
	if v := req.GetMeaningUpright(); v != "" {
		c.MeaningUpright = v
	}
	if v := req.GetMeaningReversed(); v != "" {
		c.MeaningReversed = v
	}
	if err := h.deckRepo.UpdateCard(ctx, c); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toCardInfo(c), nil
}

// ── Spread RPCs ───────────────────────────────────────────────────────────────

func (h *adminHandler) AdminListSpreads(ctx context.Context, _ *tarotv1.AdminListSpreadsRequest) (*tarotv1.AdminListSpreadsResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	spreads, err := h.deckRepo.ListSpreads(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.SpreadInfo, len(spreads))
	for i, s := range spreads {
		out[i] = toSpreadInfo(&s)
	}
	return &tarotv1.AdminListSpreadsResponse{Spreads: out}, nil
}

func (h *adminHandler) AdminCreateSpread(ctx context.Context, req *tarotv1.AdminCreateSpreadRequest) (*tarotv1.SpreadInfo, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetSlug() == "" || req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug and name are required")
	}
	s := &deck.Spread{
		Name:      req.GetName(),
		Slug:      req.GetSlug(),
		CardCount: int(req.GetCardCount()),
		Tier:      req.GetTier(),
		Positions: req.GetPositions(),
		SortOrder: int(req.GetSortOrder()),
	}
	if err := h.deckRepo.CreateSpread(ctx, s); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toSpreadInfo(s), nil
}

func (h *adminHandler) AdminUpdateSpread(ctx context.Context, req *tarotv1.AdminUpdateSpreadRequest) (*tarotv1.SpreadInfo, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	s, err := h.deckRepo.FindSpreadByID(ctx, req.GetId())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "spread not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if v := req.GetName(); v != "" {
		s.Name = v
	}
	if v := req.GetSlug(); v != "" {
		s.Slug = v
	}
	if v := req.GetCardCount(); v != 0 {
		s.CardCount = int(v)
	}
	if v := req.GetTier(); v != "" {
		s.Tier = v
	}
	if v := req.GetPositions(); v != "" {
		s.Positions = v
	}
	s.SortOrder = int(req.GetSortOrder())
	if err := h.deckRepo.UpdateSpread(ctx, s); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toSpreadInfo(s), nil
}

func (h *adminHandler) AdminDeleteSpread(ctx context.Context, req *tarotv1.AdminDeleteSpreadRequest) (*tarotv1.AdminDeleteSpreadResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := h.deckRepo.DeleteSpread(ctx, req.GetId()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.AdminDeleteSpreadResponse{}, nil
}

// ── Config RPCs ───────────────────────────────────────────────────────────────

func (h *adminHandler) ListLLMProviders(ctx context.Context, _ *tarotv1.ListLLMProvidersRequest) (*tarotv1.ListLLMProvidersResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	return &tarotv1.ListLLMProvidersResponse{Names: h.llmRegistry.Names()}, nil
}

func (h *adminHandler) ListTTSProviders(ctx context.Context, _ *tarotv1.ListTTSProvidersRequest) (*tarotv1.ListTTSProvidersResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	return &tarotv1.ListTTSProvidersResponse{Names: h.ttsRegistry.Names()}, nil
}

// ── Converters ────────────────────────────────────────────────────────────────

func toPersonaFull(p *persona.Persona) *tarotv1.PersonaFull {
	f := &tarotv1.PersonaFull{
		Id:              p.ID,
		Slug:            p.Slug,
		Name:            p.Name,
		Tier:            p.Tier,
		SystemPrompt:    p.SystemPrompt,
		LlmProviderName: p.LLMProviderName,
		LlmModel:        p.LLMModel,
		LlmTemperature:  p.LLMTemperature,
		LlmMaxTokens:    int32(p.LLMMaxTokens),
		TtsProviderName: p.TTSProviderName,
		TtsVoiceId:      p.TTSVoiceID,
		TtsSpeed:        p.TTSSpeed,
		DefaultDeckId:   p.DefaultDeckID,
		SortOrder:       int32(p.SortOrder),
		IsPublished:     p.IsPublished,
	}
	if p.AvatarURL != nil {
		f.AvatarUrl = *p.AvatarURL
	}
	if p.Tagline != nil {
		f.Tagline = *p.Tagline
	}
	if p.Description != nil {
		f.Description = *p.Description
	}
	return f
}

