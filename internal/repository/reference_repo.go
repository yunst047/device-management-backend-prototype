package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
)

// CategoryRepo provides data access for categories.
type CategoryRepo struct{ pool *pgxpool.Pool }

// NewCategoryRepo constructs a CategoryRepo.
func NewCategoryRepo(pool *pgxpool.Pool) *CategoryRepo { return &CategoryRepo{pool: pool} }

// List returns all categories ordered by name.
func (r *CategoryRepo) List(ctx context.Context) ([]models.Category, error) {
	const q = `SELECT id, name, description, created_at FROM categories ORDER BY name`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Category, 0)
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Create inserts a category.
func (r *CategoryRepo) Create(ctx context.Context, name, description string) (*models.Category, error) {
	const q = `INSERT INTO categories (name, description) VALUES ($1, $2)
	           RETURNING id, name, description, created_at`
	var c models.Category
	if err := r.pool.QueryRow(ctx, q, name, description).Scan(
		&c.ID, &c.Name, &c.Description, &c.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &c, nil
}

// LocationRepo provides data access for locations.
type LocationRepo struct{ pool *pgxpool.Pool }

// NewLocationRepo constructs a LocationRepo.
func NewLocationRepo(pool *pgxpool.Pool) *LocationRepo { return &LocationRepo{pool: pool} }

// List returns all locations ordered by name.
func (r *LocationRepo) List(ctx context.Context) ([]models.Location, error) {
	const q = `SELECT id, name, building, floor, created_at FROM locations ORDER BY name`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Location, 0)
	for rows.Next() {
		var l models.Location
		if err := rows.Scan(&l.ID, &l.Name, &l.Building, &l.Floor, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Create inserts a location.
func (r *LocationRepo) Create(ctx context.Context, name, building, floor string) (*models.Location, error) {
	const q = `INSERT INTO locations (name, building, floor) VALUES ($1, $2, $3)
	           RETURNING id, name, building, floor, created_at`
	var l models.Location
	if err := r.pool.QueryRow(ctx, q, name, building, floor).Scan(
		&l.ID, &l.Name, &l.Building, &l.Floor, &l.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &l, nil
}
