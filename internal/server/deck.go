package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/deck"
)

type deckHandler struct {
	tarotv1.UnimplementedDeckServiceServer
	repo *deck.Repo
}

func newDeckHandler(repo *deck.Repo) *deckHandler {
	return &deckHandler{repo: repo}
}

func (h *deckHandler) ListDecks(ctx context.Context, _ *tarotv1.ListDecksRequest) (*tarotv1.ListDecksResponse, error) {
	decks, err := h.repo.ListDecks(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.DeckSummary, len(decks))
	for i, d := range decks {
		out[i] = toDeckSummary(&d)
	}
	return &tarotv1.ListDecksResponse{Decks: out}, nil
}

func (h *deckHandler) GetDeck(ctx context.Context, req *tarotv1.GetDeckRequest) (*tarotv1.DeckDetail, error) {
	if req.GetSlug() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug is required")
	}
	d, err := h.repo.FindDeckBySlug(ctx, req.GetSlug())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "deck not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	cards, err := h.repo.ListCardsByDeck(ctx, d.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	cardInfos := make([]*tarotv1.CardInfo, len(cards))
	for i, c := range cards {
		cardInfos[i] = toCardInfo(&c)
	}
	detail := &tarotv1.DeckDetail{
		Id:        d.ID,
		Name:      d.Name,
		Slug:      d.Slug,
		IsDefault: d.IsDefault,
		Cards:     cardInfos,
	}
	if d.Description != nil {
		detail.Description = *d.Description
	}
	if d.CoverURL != nil {
		detail.CoverUrl = *d.CoverURL
	}
	return detail, nil
}

func (h *deckHandler) ListSpreads(ctx context.Context, _ *tarotv1.ListSpreadsRequest) (*tarotv1.ListSpreadsResponse, error) {
	spreads, err := h.repo.ListSpreads(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.SpreadInfo, len(spreads))
	for i, s := range spreads {
		out[i] = toSpreadInfo(&s)
	}
	return &tarotv1.ListSpreadsResponse{Spreads: out}, nil
}

func toDeckSummary(d *deck.Deck) *tarotv1.DeckSummary {
	s := &tarotv1.DeckSummary{
		Id:        d.ID,
		Name:      d.Name,
		Slug:      d.Slug,
		IsDefault: d.IsDefault,
	}
	if d.Description != nil {
		s.Description = *d.Description
	}
	if d.CoverURL != nil {
		s.CoverUrl = *d.CoverURL
	}
	return s
}

func toCardInfo(c *deck.Card) *tarotv1.CardInfo {
	ci := &tarotv1.CardInfo{
		Id:               c.ID,
		CardNumber:       int32(c.CardNumber),
		Arcana:           c.Arcana,
		Name:             c.Name,
		ImageUrl:         c.ImageURL,
		KeywordsUpright:  c.KeywordsUpright,
		KeywordsReversed: c.KeywordsReversed,
		MeaningUpright:   c.MeaningUpright,
		MeaningReversed:  c.MeaningReversed,
	}
	if c.Suit != nil {
		ci.Suit = *c.Suit
	}
	if c.Rank != nil {
		ci.Rank = *c.Rank
	}
	return ci
}

func toSpreadInfo(s *deck.Spread) *tarotv1.SpreadInfo {
	return &tarotv1.SpreadInfo{
		Id:        s.ID,
		Name:      s.Name,
		Slug:      s.Slug,
		CardCount: int32(s.CardCount),
		Tier:      s.Tier,
		Positions: s.Positions,
		SortOrder: int32(s.SortOrder),
	}
}
