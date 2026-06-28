package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
)

// DashboardRepo aggregates statistics for the dashboard.
type DashboardRepo struct{ pool *pgxpool.Pool }

// NewDashboardRepo constructs a DashboardRepo.
func NewDashboardRepo(pool *pgxpool.Pool) *DashboardRepo { return &DashboardRepo{pool: pool} }

// CountByName is a generic label/count pair.
type CountByName struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Stats is the dashboard statistics payload.
type Stats struct {
	TotalDevices      int                `json:"total_devices"`
	CountByStatus     map[string]int     `json:"count_by_status"`
	DevicesByCategory []CountByName      `json:"devices_by_category"`
	RecentLogs        []models.DeviceLog `json:"recent_logs"`
}

// GetStats computes dashboard statistics.
func (r *DashboardRepo) GetStats(ctx context.Context, logs []models.DeviceLog) (*Stats, error) {
	s := &Stats{
		CountByStatus:     map[string]int{},
		DevicesByCategory: []CountByName{},
		RecentLogs:        logs,
	}

	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&s.TotalDevices); err != nil {
		return nil, err
	}

	statusRows, err := r.pool.Query(ctx, `SELECT status, count(*) FROM devices GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer statusRows.Close()
	for statusRows.Next() {
		var name string
		var c int
		if err := statusRows.Scan(&name, &c); err != nil {
			return nil, err
		}
		s.CountByStatus[name] = c
	}
	if err := statusRows.Err(); err != nil {
		return nil, err
	}

	catRows, err := r.pool.Query(ctx, `
		SELECT c.name, count(d.id)
		FROM categories c
		LEFT JOIN devices d ON d.category_id = c.id
		GROUP BY c.name
		ORDER BY c.name`)
	if err != nil {
		return nil, err
	}
	defer catRows.Close()
	for catRows.Next() {
		var cb CountByName
		if err := catRows.Scan(&cb.Name, &cb.Count); err != nil {
			return nil, err
		}
		s.DevicesByCategory = append(s.DevicesByCategory, cb)
	}
	return s, catRows.Err()
}
