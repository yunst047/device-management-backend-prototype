package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
)

// TopologyRepo provides data access for topologies.
type TopologyRepo struct{ pool *pgxpool.Pool }

// NewTopologyRepo constructs a TopologyRepo.
func NewTopologyRepo(pool *pgxpool.Pool) *TopologyRepo { return &TopologyRepo{pool: pool} }

// List returns all topologies.
func (r *TopologyRepo) List(ctx context.Context) ([]models.Topology, error) {
	const q = `SELECT id, name, description, graph, created_at, updated_at
	           FROM topologies ORDER BY created_at DESC`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Topology, 0)
	for rows.Next() {
		var t models.Topology
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.Graph, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetByID loads a topology by id.
func (r *TopologyRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Topology, error) {
	const q = `SELECT id, name, description, graph, created_at, updated_at FROM topologies WHERE id=$1`
	var t models.Topology
	err := r.pool.QueryRow(ctx, q, id).Scan(&t.ID, &t.Name, &t.Description, &t.Graph, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Create inserts a topology.
func (r *TopologyRepo) Create(ctx context.Context, name, description string, graph json.RawMessage) (*models.Topology, error) {
	if len(graph) == 0 {
		graph = json.RawMessage(`{"nodes":[],"edges":[]}`)
	}
	const q = `INSERT INTO topologies (name, description, graph) VALUES ($1, $2, $3)
	           RETURNING id, name, description, graph, created_at, updated_at`
	var t models.Topology
	if err := r.pool.QueryRow(ctx, q, name, description, graph).Scan(
		&t.ID, &t.Name, &t.Description, &t.Graph, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &t, nil
}

// Update modifies a topology.
func (r *TopologyRepo) Update(ctx context.Context, id uuid.UUID, name, description string, graph json.RawMessage) (*models.Topology, error) {
	if len(graph) == 0 {
		graph = json.RawMessage(`{"nodes":[],"edges":[]}`)
	}
	const q = `UPDATE topologies SET name=$1, description=$2, graph=$3, updated_at=now()
	           WHERE id=$4
	           RETURNING id, name, description, graph, created_at, updated_at`
	var t models.Topology
	err := r.pool.QueryRow(ctx, q, name, description, graph, id).Scan(
		&t.ID, &t.Name, &t.Description, &t.Graph, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Delete removes a topology.
func (r *TopologyRepo) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM topologies WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
