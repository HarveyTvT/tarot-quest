package deck

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("not found")

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) ListDecks(ctx context.Context) ([]Deck, error) {
	var decks []Deck
	err := r.db.NewSelect().Model(&decks).OrderExpr("id ASC").Scan(ctx)
	return decks, err
}

func (r *Repo) FindDeckBySlug(ctx context.Context, slug string) (*Deck, error) {
	d := new(Deck)
	err := r.db.NewSelect().Model(d).Where("slug = ?", slug).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

func (r *Repo) FindDeckByID(ctx context.Context, id int64) (*Deck, error) {
	d := new(Deck)
	err := r.db.NewSelect().Model(d).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

func (r *Repo) CreateDeck(ctx context.Context, d *Deck) error {
	_, err := r.db.NewInsert().Model(d).Exec(ctx)
	return err
}

func (r *Repo) UpdateDeck(ctx context.Context, d *Deck) error {
	_, err := r.db.NewUpdate().Model(d).WherePK().Exec(ctx)
	return err
}

func (r *Repo) ListCardsByDeck(ctx context.Context, deckID int64) ([]Card, error) {
	var cards []Card
	err := r.db.NewSelect().Model(&cards).
		Where("deck_id = ?", deckID).
		OrderExpr("card_number ASC").
		Scan(ctx)
	return cards, err
}

func (r *Repo) FindCardByID(ctx context.Context, id int64) (*Card, error) {
	c := new(Card)
	err := r.db.NewSelect().Model(c).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (r *Repo) UpdateCard(ctx context.Context, c *Card) error {
	_, err := r.db.NewUpdate().Model(c).WherePK().Exec(ctx)
	return err
}

func (r *Repo) ListSpreads(ctx context.Context) ([]Spread, error) {
	var spreads []Spread
	err := r.db.NewSelect().Model(&spreads).OrderExpr("sort_order ASC, id ASC").Scan(ctx)
	return spreads, err
}

func (r *Repo) FindSpreadByID(ctx context.Context, id int64) (*Spread, error) {
	s := new(Spread)
	err := r.db.NewSelect().Model(s).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *Repo) FindSpreadBySlug(ctx context.Context, slug string) (*Spread, error) {
	s := new(Spread)
	err := r.db.NewSelect().Model(s).Where("slug = ?", slug).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *Repo) CreateSpread(ctx context.Context, s *Spread) error {
	_, err := r.db.NewInsert().Model(s).Exec(ctx)
	return err
}

func (r *Repo) UpdateSpread(ctx context.Context, s *Spread) error {
	_, err := r.db.NewUpdate().Model(s).WherePK().Exec(ctx)
	return err
}

func (r *Repo) DeleteSpread(ctx context.Context, id int64) error {
	_, err := r.db.NewDelete().Model((*Spread)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}
