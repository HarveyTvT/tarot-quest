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

// defaultEdgeTTSBaseURL is the realdubbing.com endpoint that proxies
// to Microsoft Edge TTS. The path /api/tts/generate is appended.
const defaultEdgeTTSBaseURL = "https://realdubbing.com"

// EdgeTTS implements Synthesizer using the third-party realdubbing.com
// proxy for Microsoft Edge TTS. No authentication is required by the
// upstream as of P2; voice IDs use the standard Microsoft naming.
type EdgeTTS struct {
	name    string
	baseURL string
	http    *http.Client
}

// NewEdgeTTS constructs a Synthesizer. If baseURL is empty, it defaults
// to the realdubbing.com endpoint.
func NewEdgeTTS(name, baseURL string) *EdgeTTS {
	if baseURL == "" {
		baseURL = defaultEdgeTTSBaseURL
	}
	return &EdgeTTS{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

func (e *EdgeTTS) Name() string { return e.name }

type edgeTTSRequest struct {
	Text   string `json:"text"`
	Voice  string `json:"voice"`
	Format string `json:"format"`
}

func (e *EdgeTTS) Synthesize(ctx context.Context, req SynthRequest) (SynthResponse, error) {
	body := edgeTTSRequest{
		Text:   req.Text,
		Voice:  req.VoiceID,
		Format: "mp3",
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/api/tts/generate", bytes.NewReader(raw))
	if err != nil {
		return SynthResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "audio/mpeg, */*")
	// Origin/Referer are not required by the upstream but match the
	// browser-side request shape so we are less likely to get rate
	// limited or fingerprinted as an unusual client.
	httpReq.Header.Set("Origin", defaultEdgeTTSBaseURL)
	httpReq.Header.Set("Referer", defaultEdgeTTSBaseURL+"/")

	resp, err := e.http.Do(httpReq)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return SynthResponse{}, fmt.Errorf("edge_tts (realdubbing) returned %d: %s", resp.StatusCode, string(respBody))
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "audio/") {
		respBody, _ := io.ReadAll(resp.Body)
		return SynthResponse{}, fmt.Errorf("edge_tts unexpected content-type %q: %s", contentType, string(respBody))
	}

	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("read audio body: %w", err)
	}

	return SynthResponse{
		Audio:    audio,
		MimeType: contentType,
	}, nil
}

// curatedEdgeVoices is a small hand-picked list of common Microsoft
// Edge TTS voices for use in admin dropdowns. The realdubbing.com
// proxy does not expose a voice listing endpoint, and Microsoft's
// official list is ~300 voices long. This curated set covers the
// languages Tarot Quest supports in MVP.
var curatedEdgeVoices = []Voice{
	{ID: "zh-CN-XiaoxiaoNeural", Name: "晓晓 (Xiaoxiao)", Language: "zh-CN", Gender: "female", Description: "温柔治愈"},
	{ID: "zh-CN-YunxiNeural", Name: "云希 (Yunxi)", Language: "zh-CN", Gender: "male", Description: "明亮阳光"},
	{ID: "zh-CN-YunjianNeural", Name: "云健 (Yunjian)", Language: "zh-CN", Gender: "male", Description: "沉稳深邃"},
	{ID: "zh-CN-XiaoyiNeural", Name: "晓伊 (Xiaoyi)", Language: "zh-CN", Gender: "female", Description: "活泼俏皮"},
	{ID: "en-US-AriaNeural", Name: "Aria", Language: "en-US", Gender: "female", Description: "Conversational and friendly"},
	{ID: "en-US-GuyNeural", Name: "Guy", Language: "en-US", Gender: "male", Description: "Newscast-style"},
	{ID: "en-US-JennyNeural", Name: "Jenny", Language: "en-US", Gender: "female", Description: "Warm and engaging"},
	{ID: "ja-JP-NanamiNeural", Name: "Nanami", Language: "ja-JP", Gender: "female", Description: "Calm and gentle"},
}

// ListVoices returns a curated subset of Microsoft Edge TTS voices.
// The list is intentionally small; admins who need a different voice
// can specify any valid Microsoft Edge TTS voice ID directly when
// editing a persona — the upstream proxy accepts any valid ID, not
// just the curated ones returned here.
func (e *EdgeTTS) ListVoices(_ context.Context) ([]Voice, error) {
	out := make([]Voice, len(curatedEdgeVoices))
	copy(out, curatedEdgeVoices)
	return out, nil
}
