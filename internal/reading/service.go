package reading

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

const audioPresignTTL = 1 * time.Hour

type Service struct {
	repo        *Repo
	personaRepo *persona.Repo
	deckRepo    *deck.Repo
	llm         *llm.Registry
	tts         *tts.Registry
	storage     storage.Storage
}

func NewService(
	repo *Repo,
	personaRepo *persona.Repo,
	deckRepo *deck.Repo,
	llmReg *llm.Registry,
	ttsReg *tts.Registry,
	stor storage.Storage,
) *Service {
	return &Service{
		repo:        repo,
		personaRepo: personaRepo,
		deckRepo:    deckRepo,
		llm:         llmReg,
		tts:         ttsReg,
		storage:     stor,
	}
}

// --- Types ---

type CreateReadingResult struct {
	ReadingID int64
	Cards     []DrawnCardWithInfo
}

type DrawnCardWithInfo struct {
	PositionIndex int
	Card          *deck.Card
	Reversed      bool
}

type StreamChunk struct {
	Delta           string
	Done            bool
	MessageID       int64
	AudioURL        string
	AudioDurationMs int
	AudioError      string
}

type GetReadingResult struct {
	Reading  *Reading
	Cards    []DrawnCardWithInfo
	Messages []MessageWithAudioURL
}

type MessageWithAudioURL struct {
	Message  *ReadingMessage
	AudioURL string
}

type RegenerateAudioResult struct {
	AudioURL        string
	AudioDurationMs int
	AudioError      string
}

// --- CreateReading ---

func (s *Service) CreateReading(ctx context.Context, uc *auth.UserContext, personaID, spreadID, deckID int64, question string) (*CreateReadingResult, error) {
	p, err := s.personaRepo.FindByID(ctx, personaID)
	if err != nil {
		return nil, fmt.Errorf("persona: %w", err)
	}
	if p.Tier == "paid" && (uc.IsAnonymous || uc.Tier != "paid") {
		return nil, fmt.Errorf("TAROT_SUBSCRIPTION_REQUIRED")
	}

	sp, err := s.deckRepo.FindSpreadByID(ctx, spreadID)
	if err != nil {
		return nil, fmt.Errorf("spread: %w", err)
	}
	if sp.Tier == "paid" && (uc.IsAnonymous || uc.Tier != "paid") {
		return nil, fmt.Errorf("TAROT_SPREAD_TIER_REQUIRED")
	}

	if deckID == 0 {
		deckID = p.DefaultDeckID
	}

	cards, err := s.deckRepo.ListCardsByDeck(ctx, deckID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}
	cardIDs := make([]int64, len(cards))
	cardMap := make(map[int64]*deck.Card, len(cards))
	for i, c := range cards {
		cardIDs[i] = c.ID
		cc := c
		cardMap[c.ID] = &cc
	}

	drawn, err := ShuffleAndDraw(cardIDs, sp.CardCount)
	if err != nil {
		return nil, fmt.Errorf("shuffle: %w", err)
	}

	rd := &Reading{
		PersonaID: personaID,
		DeckID:    deckID,
		SpreadID:  spreadID,
		Question:  question,
		Status:    "drawn",
		StartedAt: time.Now(),
	}
	if uc.IsAnonymous && uc.AnonSessionID != "" {
		rd.AnonSessionID = &uc.AnonSessionID
	} else if !uc.IsAnonymous {
		rd.UserID = &uc.UserID
	}

	if err := s.repo.CreateReading(ctx, rd); err != nil {
		return nil, fmt.Errorf("create reading: %w", err)
	}

	rcards := make([]ReadingCard, len(drawn))
	for i, d := range drawn {
		rcards[i] = ReadingCard{
			ReadingID:     rd.ID,
			PositionIndex: d.PositionIndex,
			CardID:        d.CardID,
			Reversed:      d.Reversed,
		}
	}
	if err := s.repo.CreateReadingCards(ctx, rcards); err != nil {
		return nil, fmt.Errorf("create reading cards: %w", err)
	}

	result := &CreateReadingResult{
		ReadingID: rd.ID,
		Cards:     make([]DrawnCardWithInfo, len(drawn)),
	}
	for i, d := range drawn {
		result.Cards[i] = DrawnCardWithInfo{
			PositionIndex: d.PositionIndex,
			Card:          cardMap[d.CardID],
			Reversed:      d.Reversed,
		}
	}
	return result, nil
}

// --- Streaming ---

func (s *Service) StreamInterpretation(ctx context.Context, uc *auth.UserContext, readingID int64, sendChunk func(StreamChunk) error) error {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return fmt.Errorf("find reading: %w", err)
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return err
	}
	if rd.Status != "drawn" {
		return fmt.Errorf("reading already interpreted")
	}

	p, err := s.personaRepo.FindByID(ctx, rd.PersonaID)
	if err != nil {
		return fmt.Errorf("find persona: %w", err)
	}
	sp, err := s.deckRepo.FindSpreadByID(ctx, rd.SpreadID)
	if err != nil {
		return fmt.Errorf("find spread: %w", err)
	}

	drawnCards, err := s.loadDrawnCardsWithInfo(ctx, readingID, rd.DeckID)
	if err != nil {
		return err
	}

	cardSummary := buildCardSummary(drawnCards, sp.Positions)
	systemMsg := fmt.Sprintf("%s\n\n%s\n\nUser's question: %s", p.SystemPrompt, cardSummary, rd.Question)

	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: systemMsg},
		{Role: llm.RoleUser, Content: rd.Question},
	}

	return s.streamAndPersist(ctx, readingID, p, messages, sendChunk)
}

func (s *Service) StreamFollowUp(ctx context.Context, uc *auth.UserContext, readingID int64, question string, sendChunk func(StreamChunk) error) error {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return fmt.Errorf("find reading: %w", err)
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return err
	}
	if uc.IsAnonymous {
		return fmt.Errorf("TAROT_LOGIN_REQUIRED")
	}
	if uc.Tier == "free" && rd.FollowUpCount >= 3 {
		return fmt.Errorf("TAROT_QUOTA_EXCEEDED")
	}

	p, err := s.personaRepo.FindByID(ctx, rd.PersonaID)
	if err != nil {
		return fmt.Errorf("find persona: %w", err)
	}
	sp, err := s.deckRepo.FindSpreadByID(ctx, rd.SpreadID)
	if err != nil {
		return fmt.Errorf("find spread: %w", err)
	}

	drawnCards, err := s.loadDrawnCardsWithInfo(ctx, readingID, rd.DeckID)
	if err != nil {
		return err
	}

	existingMsgs, err := s.repo.ListMessagesByReading(ctx, readingID)
	if err != nil {
		return fmt.Errorf("list messages: %w", err)
	}

	cardSummary := buildCardSummary(drawnCards, sp.Positions)
	systemMsg := fmt.Sprintf("%s\n\n%s\n\nUser's question: %s", p.SystemPrompt, cardSummary, rd.Question)

	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: systemMsg},
	}
	for _, m := range existingMsgs {
		switch m.Role {
		case "user":
			messages = append(messages, llm.Message{Role: llm.RoleUser, Content: m.Content})
		case "assistant":
			messages = append(messages, llm.Message{Role: llm.RoleAssistant, Content: m.Content})
		}
	}
	messages = append(messages, llm.Message{Role: llm.RoleUser, Content: question})

	userMsg := &ReadingMessage{
		ReadingID: readingID,
		Role:      "user",
		Content:   question,
	}
	if err := s.repo.CreateMessage(ctx, userMsg); err != nil {
		return fmt.Errorf("save user message: %w", err)
	}
	if err := s.repo.IncrementFollowUpCount(ctx, readingID); err != nil {
		return fmt.Errorf("increment follow-up: %w", err)
	}

	return s.streamAndPersist(ctx, readingID, p, messages, sendChunk)
}

func (s *Service) streamAndPersist(ctx context.Context, readingID int64, p *persona.Persona, messages []llm.Message, sendChunk func(StreamChunk) error) error {
	provider, err := s.llm.Get(p.LLMProviderName)
	if err != nil {
		return fmt.Errorf("llm provider %q: %w", p.LLMProviderName, err)
	}

	chunks, err := provider.ChatStream(ctx, llm.ChatRequest{
		Model:       p.LLMModel,
		Messages:    messages,
		Temperature: float32(p.LLMTemperature),
		MaxTokens:   p.LLMMaxTokens,
	})
	if err != nil {
		return fmt.Errorf("llm stream start: %w", err)
	}

	var fullContent strings.Builder
	var promptTokens, completionTokens int

	for chunk := range chunks {
		if chunk.Err != nil {
			return fmt.Errorf("llm stream: %w", chunk.Err)
		}
		if chunk.Delta != "" {
			fullContent.WriteString(chunk.Delta)
			if err := sendChunk(StreamChunk{Delta: chunk.Delta}); err != nil {
				return err
			}
		}
		if chunk.PromptTokens > 0 {
			promptTokens = chunk.PromptTokens
		}
		if chunk.CompletionTokens > 0 {
			completionTokens = chunk.CompletionTokens
		}
	}

	msg := &ReadingMessage{
		ReadingID:        readingID,
		Role:             "assistant",
		Content:          fullContent.String(),
		TokensPrompt:     &promptTokens,
		TokensCompletion: &completionTokens,
		LLMProviderName:  &p.LLMProviderName,
		LLMModel:         &p.LLMModel,
	}
	if err := s.repo.CreateMessage(ctx, msg); err != nil {
		return fmt.Errorf("save message: %w", err)
	}

	s.repo.UpdateReadingStatus(ctx, readingID, "interpreted")

	audioURL, durationMs, audioErr := s.synthesizeAndUpload(ctx, readingID, msg.ID, p, fullContent.String())
	objectKey := fmt.Sprintf("tarot/readings/%d/messages/%d.mp3", readingID, msg.ID)
	if audioErr != "" {
		s.repo.UpdateMessageAudio(ctx, msg.ID, "", 0, audioErr)
	} else {
		s.repo.UpdateMessageAudio(ctx, msg.ID, objectKey, durationMs, "")
	}

	return sendChunk(StreamChunk{
		Done:            true,
		MessageID:       msg.ID,
		AudioURL:        audioURL,
		AudioDurationMs: durationMs,
		AudioError:      audioErr,
	})
}

func (s *Service) synthesizeAndUpload(ctx context.Context, readingID, messageID int64, p *persona.Persona, text string) (audioURL string, durationMs int, audioErr string) {
	synth, err := s.tts.Get(p.TTSProviderName)
	if err != nil {
		return "", 0, fmt.Sprintf("tts provider %q: %v", p.TTSProviderName, err)
	}

	resp, err := synth.Synthesize(ctx, tts.SynthRequest{
		Text:    text,
		VoiceID: p.TTSVoiceID,
	})
	if err != nil {
		return "", 0, fmt.Sprintf("tts synthesize: %v", err)
	}

	objectKey := fmt.Sprintf("tarot/readings/%d/messages/%d.mp3", readingID, messageID)
	if err := s.storage.Put(ctx, objectKey, bytes.NewReader(resp.Audio), resp.MimeType, int64(len(resp.Audio))); err != nil {
		return "", 0, fmt.Sprintf("storage put: %v", err)
	}

	url, err := s.storage.PresignGetURL(ctx, objectKey, audioPresignTTL)
	if err != nil {
		return "", resp.DurationMs, fmt.Sprintf("presign: %v", err)
	}

	return url, resp.DurationMs, ""
}

// --- Non-streaming methods ---

func (s *Service) GetReading(ctx context.Context, uc *auth.UserContext, readingID int64) (*GetReadingResult, error) {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return nil, err
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return nil, err
	}

	cards, err := s.loadDrawnCardsWithInfo(ctx, readingID, rd.DeckID)
	if err != nil {
		return nil, err
	}

	msgs, err := s.repo.ListMessagesByReading(ctx, readingID)
	if err != nil {
		return nil, err
	}

	msgsWithURL := make([]MessageWithAudioURL, len(msgs))
	for i := range msgs {
		m := msgs[i]
		var audioURL string
		if m.AudioObjectKey != nil && *m.AudioObjectKey != "" {
			url, err := s.storage.PresignGetURL(ctx, *m.AudioObjectKey, audioPresignTTL)
			if err == nil {
				audioURL = url
			}
		}
		msgsWithURL[i] = MessageWithAudioURL{Message: &m, AudioURL: audioURL}
	}

	return &GetReadingResult{Reading: rd, Cards: cards, Messages: msgsWithURL}, nil
}

func (s *Service) ListMyReadings(ctx context.Context, userID int64, limit, offset int) ([]Reading, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListByUser(ctx, userID, limit, offset)
}

func (s *Service) ClaimAnonymousReadings(ctx context.Context, userID int64, anonSessionID string) (int64, error) {
	return s.repo.ClaimAnonymous(ctx, userID, anonSessionID)
}

func (s *Service) CloseReading(ctx context.Context, uc *auth.UserContext, readingID int64) error {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return err
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return err
	}
	return s.repo.UpdateReadingStatus(ctx, readingID, "closed")
}

func (s *Service) RegenerateMessageAudio(ctx context.Context, uc *auth.UserContext, readingID, messageID int64) (*RegenerateAudioResult, error) {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return nil, err
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return nil, err
	}

	msg, err := s.repo.FindMessageByID(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if msg.ReadingID != readingID || msg.Role != "assistant" {
		return nil, fmt.Errorf("message not found")
	}

	p, err := s.personaRepo.FindByID(ctx, rd.PersonaID)
	if err != nil {
		return nil, err
	}

	audioURL, durationMs, audioErr := s.synthesizeAndUpload(ctx, readingID, messageID, p, msg.Content)
	objectKey := fmt.Sprintf("tarot/readings/%d/messages/%d.mp3", readingID, messageID)
	if audioErr != "" {
		s.repo.UpdateMessageAudio(ctx, messageID, "", 0, audioErr)
	} else {
		s.repo.UpdateMessageAudio(ctx, messageID, objectKey, durationMs, "")
	}

	return &RegenerateAudioResult{AudioURL: audioURL, AudioDurationMs: durationMs, AudioError: audioErr}, nil
}

// --- Helpers ---

func (s *Service) loadDrawnCardsWithInfo(ctx context.Context, readingID, deckID int64) ([]DrawnCardWithInfo, error) {
	rcards, err := s.repo.ListReadingCards(ctx, readingID)
	if err != nil {
		return nil, fmt.Errorf("list reading cards: %w", err)
	}
	allCards, err := s.deckRepo.ListCardsByDeck(ctx, deckID)
	if err != nil {
		return nil, fmt.Errorf("list deck cards: %w", err)
	}
	cardMap := make(map[int64]*deck.Card, len(allCards))
	for i := range allCards {
		cardMap[allCards[i].ID] = &allCards[i]
	}
	result := make([]DrawnCardWithInfo, len(rcards))
	for i, rc := range rcards {
		result[i] = DrawnCardWithInfo{
			PositionIndex: rc.PositionIndex,
			Card:          cardMap[rc.CardID],
			Reversed:      rc.Reversed,
		}
	}
	return result, nil
}

func (s *Service) checkReadingAccess(uc *auth.UserContext, rd *Reading) error {
	if uc.IsAnonymous {
		if rd.AnonSessionID == nil || *rd.AnonSessionID != uc.AnonSessionID {
			return fmt.Errorf("reading not found")
		}
		return nil
	}
	if rd.UserID == nil || *rd.UserID != uc.UserID {
		return fmt.Errorf("reading not found")
	}
	return nil
}

func buildCardSummary(cards []DrawnCardWithInfo, positions string) string {
	var posNames []struct {
		Index       int    `json:"index"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	json.Unmarshal([]byte(positions), &posNames)

	posMap := make(map[int]string)
	for _, p := range posNames {
		posMap[p.Index] = p.Name
	}

	var sb strings.Builder
	sb.WriteString("Cards drawn:\n")
	for _, c := range cards {
		posName := posMap[c.PositionIndex]
		if posName == "" {
			posName = fmt.Sprintf("Position %d", c.PositionIndex+1)
		}
		orientation := "Upright"
		if c.Reversed {
			orientation = "Reversed"
		}
		sb.WriteString(fmt.Sprintf("- %s: %s (%s)\n", posName, c.Card.Name, orientation))
	}
	return sb.String()
}
