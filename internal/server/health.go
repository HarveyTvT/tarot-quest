package server

import (
	"context"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
)

// healthService is the in-process implementation of tarot.v1.HealthService.
type healthService struct {
	tarotv1.UnimplementedHealthServiceServer
	version string
}

func newHealthService(version string) *healthService {
	return &healthService{version: version}
}

func (h *healthService) Check(_ context.Context, _ *tarotv1.CheckRequest) (*tarotv1.CheckResponse, error) {
	return &tarotv1.CheckResponse{
		Status:  "ok",
		Version: h.version,
	}, nil
}
