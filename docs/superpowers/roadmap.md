# Tarot Quest Implementation Roadmap

The full design spec is at `docs/superpowers/specs/2026-04-07-tarot-quest-design.md`. It is decomposed into 8 sequential phases, each delivered as an independent implementation plan in `docs/superpowers/plans/`. Each phase produces working, independently testable software.

| Phase | Scope | Depends on | Status | Plan |
|---|---|---|---|---|
| **P1** | Infrastructure scaffolding: proto pipeline (buf + grpc-gateway + openapi), bun/MySQL, embedded SQL migrations, gin + grpc-gateway in-process server with HealthService, single binary, Docker compose | — | DONE (tag `p1-scaffolding-complete`) | [2026-04-07-p1-infrastructure-scaffolding.md](plans/2026-04-07-p1-infrastructure-scaffolding.md) |
| **P2** | LLM / TTS / OSS abstraction layer: `internal/llm` (Provider interface + openai_compatible impl + Registry), `internal/tts` (Synthesizer interface + ElevenLabs/edge-tts + Registry), `internal/storage` (Aliyun OSS client + presigned URLs) | P1 | DONE | [2026-04-08-p2-llm-tts-oss-abstractions.md](plans/2026-04-08-p2-llm-tts-oss-abstractions.md) |
| **P3** | Auth module: users/sms_codes/sessions tables, JWT middleware, AuthService proto+handler, SMS login, WeChat OAuth (mockable), `/auth/me` etc. | P1 | DONE | [2026-04-10-p3-auth-module.md](plans/2026-04-10-p3-auth-module.md) |
| **P4** | Persona / Deck / Spread: tables + Waite 78-card seed + 5 spread seeds, public list/get APIs, AdminService CRUD for personas/decks/spreads, multipart upload handler exception | P1, P2, P3 | DONE | [2026-04-10-p4-persona-deck-spread.md](plans/2026-04-10-p4-persona-deck-spread.md) |
| **P5** | Reading core: readings/reading_cards/reading_messages tables, CreateReading (shuffle + tier check), StreamInterpretation (SSE + LLM stream + TTS + OSS + presign), StreamFollowUp (with quota), ClaimAnonymousReadings, GetReading/ListMyReadings (with audio URL re-presigning), RegenerateMessageAudio | P1, P2, P3, P4 | DONE | [2026-04-10-p5-reading-core.md](plans/2026-04-10-p5-reading-core.md) |
| **P6** | Payment & subscription: subscription_plans/orders/subscriptions tables, PaymentService, Alipay + WeChat Pay channel adapters, callback signature verification + idempotent fulfillment, AdminPlan CRUD, order queries | P1, P3 | not started | — |
| **P7** | Public frontend SPA (`web/`): Vite + React + router + Zustand + TanStack Query + openapi codegen, login, persona list, reading flow (SSE consumption + audio playback), history, subscription page, checkout, login conversion modal | P3-P6 | not started | — |
| **P8** | Admin SPA (`web-admin/`) + dual SPA embedding: Vite + React admin + all management pages, `//go:embed` dual SPA, SPA fallback routing, production build script | P7 (or parallel) | not started | — |

## Conventions

- Each phase is executed on its own branch: `feat/p<N>-<short-topic>`
- Each phase ends with a git tag: `p<N>-<topic>-complete`
- Each phase plan follows the `superpowers:writing-plans` template (TDD steps with checkboxes)
- Each phase is executed via `superpowers:subagent-driven-development`
- Architectural rule (see spec section 4): all business HTTP endpoints go through grpc-gateway `RegisterXxxHandlerServer`. The single exception (multipart upload) is documented in `internal/server/server.go` with a `TODO(P7-admin-uploads)` comment.
