package persona

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("persona not found")

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) ListPublished(ctx context.Context) ([]Persona, error) {
	var personas []Persona
	err := r.db.NewSelect().Model(&personas).
		Where("is_published = TRUE").
		OrderExpr("sort_order ASC, id ASC").
		Scan(ctx)
	return personas, err
}

func (r *Repo) FindBySlug(ctx context.Context, slug string) (*Persona, error) {
	p := new(Persona)
	err := r.db.NewSelect().Model(p).
		Where("slug = ?", slug).
		Where("is_published = TRUE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repo) ListAll(ctx context.Context) ([]Persona, error) {
	var personas []Persona
	err := r.db.NewSelect().Model(&personas).
		OrderExpr("sort_order ASC, id ASC").
		Scan(ctx)
	return personas, err
}

func (r *Repo) FindByID(ctx context.Context, id int64) (*Persona, error) {
	p := new(Persona)
	err := r.db.NewSelect().Model(p).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repo) Create(ctx context.Context, p *Persona) error {
	_, err := r.db.NewInsert().Model(p).Exec(ctx)
	return err
}

func (r *Repo) Update(ctx context.Context, p *Persona) error {
	_, err := r.db.NewUpdate().Model(p).WherePK().Exec(ctx)
	return err
}

func (r *Repo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.NewDelete().Model((*Persona)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *Repo) SetPublished(ctx context.Context, id int64, published bool) error {
	_, err := r.db.NewUpdate().Model((*Persona)(nil)).
		Set("is_published = ?", published).
		Where("id = ?", id).
		Exec(ctx)
	return err
}
