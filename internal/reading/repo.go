package reading

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("not found")

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) CreateReading(ctx context.Context, rd *Reading) error {
	_, err := r.db.NewInsert().Model(rd).Exec(ctx)
	return err
}

func (r *Repo) FindReadingByID(ctx context.Context, id int64) (*Reading, error) {
	rd := new(Reading)
	err := r.db.NewSelect().Model(rd).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return rd, err
}

func (r *Repo) UpdateReadingStatus(ctx context.Context, id int64, status string) error {
	q := r.db.NewUpdate().Model((*Reading)(nil)).
		Set("status = ?", status).
		Where("id = ?", id)
	if status == "closed" {
		now := time.Now()
		q = q.Set("closed_at = ?", now)
	}
	_, err := q.Exec(ctx)
	return err
}

func (r *Repo) IncrementFollowUpCount(ctx context.Context, id int64) error {
	_, err := r.db.NewUpdate().Model((*Reading)(nil)).
		Set("follow_up_count = follow_up_count + 1").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *Repo) ListByUser(ctx context.Context, userID int64, limit, offset int) ([]Reading, error) {
	var readings []Reading
	err := r.db.NewSelect().Model(&readings).
		Where("user_id = ?", userID).
		OrderExpr("started_at DESC").
		Limit(limit).Offset(offset).
		Scan(ctx)
	return readings, err
}

func (r *Repo) ClaimAnonymous(ctx context.Context, userID int64, anonSessionID string) (int64, error) {
	res, err := r.db.NewUpdate().Model((*Reading)(nil)).
		Set("user_id = ?", userID).
		Set("anon_session_id = NULL").
		Where("anon_session_id = ?", anonSessionID).
		Exec(ctx)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (r *Repo) CreateReadingCards(ctx context.Context, cards []ReadingCard) error {
	if len(cards) == 0 {
		return nil
	}
	_, err := r.db.NewInsert().Model(&cards).Exec(ctx)
	return err
}

func (r *Repo) ListReadingCards(ctx context.Context, readingID int64) ([]ReadingCard, error) {
	var cards []ReadingCard
	err := r.db.NewSelect().Model(&cards).
		Where("reading_id = ?", readingID).
		OrderExpr("position_index ASC").
		Scan(ctx)
	return cards, err
}

func (r *Repo) CreateMessage(ctx context.Context, msg *ReadingMessage) error {
	_, err := r.db.NewInsert().Model(msg).Exec(ctx)
	return err
}

func (r *Repo) FindMessageByID(ctx context.Context, id int64) (*ReadingMessage, error) {
	msg := new(ReadingMessage)
	err := r.db.NewSelect().Model(msg).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return msg, err
}

func (r *Repo) UpdateMessageAudio(ctx context.Context, id int64, objectKey string, durationMs int, audioErr string) error {
	q := r.db.NewUpdate().Model((*ReadingMessage)(nil)).Where("id = ?", id)
	if audioErr != "" {
		q = q.Set("audio_error = ?", audioErr)
	} else {
		q = q.Set("audio_object_key = ?", objectKey).
			Set("audio_duration_ms = ?", durationMs).
			Set("audio_error = NULL")
	}
	_, err := q.Exec(ctx)
	return err
}

func (r *Repo) ListMessagesByReading(ctx context.Context, readingID int64) ([]ReadingMessage, error) {
	var msgs []ReadingMessage
	err := r.db.NewSelect().Model(&msgs).
		Where("reading_id = ?", readingID).
		OrderExpr("created_at ASC").
		Scan(ctx)
	return msgs, err
}
