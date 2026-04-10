// Package server assembles the gin engine, registers grpc-gateway
// in-process handlers for every business service, and exposes the
// resulting http.Handler.
package server

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/reading"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

// Options configures the server. The Registries are constructed in
// main.go from configuration and passed in here so the server can
// hand them to business services in subsequent phases.
type Options struct {
	Version string

	LLM     *llm.Registry
	TTS     *tts.Registry
	Storage storage.Storage

	Auth       *auth.Service
	JWTManager *auth.JWTManager

	PersonaRepo *persona.Repo
	DeckRepo    *deck.Repo
	ReadingSvc  *reading.Service
}

// Server holds the assembled handler. New() returns a ready instance;
// callers wrap Handler() in their own http.Server to control listening.
type Server struct {
	engine *gin.Engine

	llmRegistry     *llm.Registry
	ttsRegistry     *tts.Registry
	storageInstance storage.Storage
}

// Handler returns the http.Handler for use with http.ListenAndServe or
// httptest.NewServer.
func (s *Server) Handler() *gin.Engine { return s.engine }

// New constructs the server. It registers HealthService directly with
// the grpc-gateway runtime using RegisterHealthServiceHandlerServer,
// which dispatches in-process — no real gRPC server, no network hop.
// New business services will be added here in subsequent phases.
func New(opts Options) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	if opts.JWTManager != nil {
		engine.Use(JWTMiddleware(opts.JWTManager))
	}

	gwMux, err := buildGatewayMux(opts)
	if err != nil {
		return nil, err
	}

	// Mount the gateway mux. The grpc-gateway runtime matches against
	// the full request path, including the /api/v1 prefix declared in
	// each proto's google.api.http annotation, so we forward anything
	// under /api/ to it.
	//
	// TODO(P7-admin-uploads): When the multipart upload handler at
	// POST /api/v1/admin/uploads/image is added, it MUST be registered
	// before this wildcard, otherwise gin's router will dispatch the
	// request to the gateway mux (which has no such route) and return
	// 404. The single hand-written gin handler is the only allowed
	// exception to the "all business endpoints go through grpc-gateway"
	// rule — see docs/superpowers/specs/2026-04-07-tarot-quest-design.md
	// section 4 ("业务接口约定").
	engine.Any("/api/*path", gin.WrapH(gwMux))

	return &Server{
		engine:          engine,
		llmRegistry:     opts.LLM,
		ttsRegistry:     opts.TTS,
		storageInstance: opts.Storage,
	}, nil
}

// buildGatewayMux registers each service implementation directly with
// the grpc-gateway runtime via the generated *HandlerServer functions.
// This is the in-process registration mode supported by grpc-gateway:
// requests are dispatched to the Go method without serializing through
// a gRPC client connection.
func buildGatewayMux(opts Options) (*runtime.ServeMux, error) {
	mux := runtime.NewServeMux()

	if err := tarotv1.RegisterHealthServiceHandlerServer(
		context.Background(),
		mux,
		newHealthService(opts.Version),
	); err != nil {
		return nil, fmt.Errorf("register health gateway: %w", err)
	}

	if opts.Auth != nil {
		if err := tarotv1.RegisterAuthServiceHandlerServer(
			context.Background(), mux, newAuthHandler(opts.Auth),
		); err != nil {
			return nil, fmt.Errorf("register auth gateway: %w", err)
		}
	}

	if opts.PersonaRepo != nil {
		if err := tarotv1.RegisterPersonaServiceHandlerServer(
			context.Background(), mux, newPersonaHandler(opts.PersonaRepo),
		); err != nil {
			return nil, fmt.Errorf("register persona gateway: %w", err)
		}
	}

	if opts.DeckRepo != nil {
		if err := tarotv1.RegisterDeckServiceHandlerServer(
			context.Background(), mux, newDeckHandler(opts.DeckRepo),
		); err != nil {
			return nil, fmt.Errorf("register deck gateway: %w", err)
		}
	}

	if opts.PersonaRepo != nil && opts.DeckRepo != nil && opts.LLM != nil && opts.TTS != nil {
		if err := tarotv1.RegisterAdminServiceHandlerServer(
			context.Background(), mux, newAdminHandler(opts.PersonaRepo, opts.DeckRepo, opts.LLM, opts.TTS),
		); err != nil {
			return nil, fmt.Errorf("register admin gateway: %w", err)
		}
	}

	if opts.ReadingSvc != nil {
		if err := tarotv1.RegisterReadingServiceHandlerServer(
			context.Background(), mux, newReadingHandler(opts.ReadingSvc),
		); err != nil {
			return nil, fmt.Errorf("register reading gateway: %w", err)
		}
	}

	return mux, nil
}
