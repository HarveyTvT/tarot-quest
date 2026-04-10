package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/persona"
)

type personaHandler struct {
	tarotv1.UnimplementedPersonaServiceServer
	repo *persona.Repo
}

func newPersonaHandler(repo *persona.Repo) *personaHandler {
	return &personaHandler{repo: repo}
}

func (h *personaHandler) ListPersonas(ctx context.Context, _ *tarotv1.ListPersonasRequest) (*tarotv1.ListPersonasResponse, error) {
	personas, err := h.repo.ListPublished(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.PersonaPublic, len(personas))
	for i, p := range personas {
		out[i] = toPersonaPublic(&p)
	}
	return &tarotv1.ListPersonasResponse{Personas: out}, nil
}

func (h *personaHandler) GetPersona(ctx context.Context, req *tarotv1.GetPersonaRequest) (*tarotv1.PersonaPublic, error) {
	if req.GetSlug() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug is required")
	}
	p, err := h.repo.FindBySlug(ctx, req.GetSlug())
	if err != nil {
		if err == persona.ErrNotFound {
			return nil, status.Error(codes.NotFound, "persona not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaPublic(p), nil
}

func toPersonaPublic(p *persona.Persona) *tarotv1.PersonaPublic {
	pub := &tarotv1.PersonaPublic{
		Id:            p.ID,
		Slug:          p.Slug,
		Name:          p.Name,
		Tier:          p.Tier,
		DefaultDeckId: p.DefaultDeckID,
	}
	if p.AvatarURL != nil {
		pub.AvatarUrl = *p.AvatarURL
	}
	if p.Tagline != nil {
		pub.Tagline = *p.Tagline
	}
	if p.Description != nil {
		pub.Description = *p.Description
	}
	return pub
}
