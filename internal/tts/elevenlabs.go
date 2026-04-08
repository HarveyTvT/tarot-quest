package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// defaultElevenLabsModelID is used when no model is specified per
// provider instance. Multilingual v2 supports a wide range of
// languages including Chinese.
const defaultElevenLabsModelID = "eleven_multilingual_v2"

// ElevenLabs implements Synthesizer against the ElevenLabs HTTP API.
// The base URL should be the host root (e.g. https://api.elevenlabs.io);
// the client appends /v1/text-to-speech/{voice_id} for synthesis and
// /v1/voices for the voice listing.
type ElevenLabs struct {
	name    string
	baseURL string
	apiKey  string
	modelID string
	http    *http.Client
}

// NewElevenLabs constructs a Synthesizer. The two-arg form keeps
// existing call sites working with the default model.
func NewElevenLabs(name, baseURL, apiKey string) *ElevenLabs {
	return NewElevenLabsWithModel(name, baseURL, apiKey, "")
}

// NewElevenLabsWithModel constructs a Synthesizer with an explicit
// model_id. Pass "" to use the default (eleven_multilingual_v2).
func NewElevenLabsWithModel(name, baseURL, apiKey, modelID string) *ElevenLabs {
	if modelID == "" {
		modelID = defaultElevenLabsModelID
	}
	return &ElevenLabs{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		modelID: modelID,
		http:    &http.Client{Timeout: 90 * time.Second},
	}
}

func (e *ElevenLabs) Name() string { return e.name }

type elevenLabsSynthRequest struct {
	Text    string `json:"text"`
	ModelID string `json:"model_id,omitempty"`
}

func (e *ElevenLabs) Synthesize(ctx context.Context, req SynthRequest) (SynthResponse, error) {
	body := elevenLabsSynthRequest{
		Text:    req.Text,
		ModelID: e.modelID,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	url := e.baseURL + "/v1/text-to-speech/" + req.VoiceID
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return SynthResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("xi-api-key", e.apiKey)
	httpReq.Header.Set("Accept", "audio/mpeg")

	resp, err := e.http.Do(httpReq)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return SynthResponse{}, fmt.Errorf("elevenlabs returned %d: %s", resp.StatusCode, string(respBody))
	}

	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("read audio body: %w", err)
	}

	mime := resp.Header.Get("Content-Type")
	if mime == "" {
		mime = "audio/mpeg"
	}

	return SynthResponse{
		Audio:    audio,
		MimeType: mime,
		// DurationMs is left zero — ElevenLabs does not return it in the
		// HTTP response. Callers that need duration must compute it from
		// the audio bytes (e.g. by parsing mp3 frames) or store it
		// separately.
	}, nil
}

type elevenLabsVoice struct {
	VoiceID     string            `json:"voice_id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Labels      map[string]string `json:"labels"`
}

type elevenLabsVoicesResponse struct {
	Voices []elevenLabsVoice `json:"voices"`
}

func (e *ElevenLabs) ListVoices(ctx context.Context) ([]Voice, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, e.baseURL+"/v1/voices", nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("xi-api-key", e.apiKey)

	resp, err := e.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("elevenlabs voices returned %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed elevenLabsVoicesResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode voices: %w", err)
	}

	voices := make([]Voice, len(parsed.Voices))
	for i, v := range parsed.Voices {
		voices[i] = Voice{
			ID:          v.VoiceID,
			Name:        v.Name,
			Language:    v.Labels["language"],
			Gender:      v.Labels["gender"],
			Description: v.Description,
		}
	}
	return voices, nil
}
