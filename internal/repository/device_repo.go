package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yunst047/device-management-backend-prototype/internal/models"
)

// DeviceRepo provides data access for devices and device logs.
type DeviceRepo struct{ pool *pgxpool.Pool }

// NewDeviceRepo constructs a DeviceRepo.
func NewDeviceRepo(pool *pgxpool.Pool) *DeviceRepo { return &DeviceRepo{pool: pool} }

// DeviceFilter captures list query parameters.
type DeviceFilter struct {
	Status     string
	CategoryID *uuid.UUID
	Query      string
	Page       int
	PageSize   int
}

// DeviceInput captures create/update payloads.
type DeviceInput struct {
	Name         string
	SerialNumber string
	CategoryID   uuid.UUID
	LocationID   *uuid.UUID
	AssignedTo   *uuid.UUID
	Status       string
	Description  string
}

const deviceSelect = `
	SELECT d.id, d.name, d.serial_number, d.category_id, d.location_id, d.assigned_to,
	       d.status, d.image_key, d.description, d.created_at, d.updated_at,
	       c.name AS category_name, l.name AS location_name, u.username AS assigned_name
	FROM devices d
	JOIN categories c ON c.id = d.category_id
	LEFT JOIN locations l ON l.id = d.location_id
	LEFT JOIN users u ON u.id = d.assigned_to`

func scanDevice(row pgx.Row) (*models.Device, error) {
	var d models.Device
	err := row.Scan(
		&d.ID, &d.Name, &d.SerialNumber, &d.CategoryID, &d.LocationID, &d.AssignedTo,
		&d.Status, &d.ImageKey, &d.Description, &d.CreatedAt, &d.UpdatedAt,
		&d.CategoryName, &d.LocationName, &d.AssignedName,
	)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// List returns devices matching the filter plus the total count for pagination.
func (r *DeviceRepo) List(ctx context.Context, f DeviceFilter) ([]models.Device, int, error) {
	conds := []string{}
	args := []any{}
	i := 1

	if f.Status != "" {
		conds = append(conds, fmt.Sprintf("d.status = $%d", i))
		args = append(args, f.Status)
		i++
	}
	if f.CategoryID != nil {
		conds = append(conds, fmt.Sprintf("d.category_id = $%d", i))
		args = append(args, *f.CategoryID)
		i++
	}
	if f.Query != "" {
		conds = append(conds, fmt.Sprintf("(d.name ILIKE $%d OR d.serial_number ILIKE $%d)", i, i))
		args = append(args, "%"+f.Query+"%")
		i++
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	// Count.
	var total int
	countQ := "SELECT count(*) FROM devices d" + where
	if err := r.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 200 {
		f.PageSize = 20
	}
	offset := (f.Page - 1) * f.PageSize

	listQ := deviceSelect + where +
		fmt.Sprintf(" ORDER BY d.created_at DESC LIMIT $%d OFFSET $%d", i, i+1)
	args = append(args, f.PageSize, offset)

	rows, err := r.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]models.Device, 0)
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *d)
	}
	return out, total, rows.Err()
}

// GetByID loads a single device with joined names.
func (r *DeviceRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Device, error) {
	row := r.pool.QueryRow(ctx, deviceSelect+" WHERE d.id = $1", id)
	d, err := scanDevice(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// Create inserts a device and a corresponding device_log entry in one tx.
func (r *DeviceRepo) Create(ctx context.Context, in DeviceInput, actor *uuid.UUID) (*models.Device, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	const q = `INSERT INTO devices (name, serial_number, category_id, location_id, assigned_to, status, description)
	           VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`
	var id uuid.UUID
	if err := tx.QueryRow(ctx, q,
		in.Name, in.SerialNumber, in.CategoryID, in.LocationID, in.AssignedTo, in.Status, in.Description,
	).Scan(&id); err != nil {
		return nil, err
	}

	if err := insertLogTx(ctx, tx, id, actor, "created", "device created"); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

// Update modifies a device and appends a device_log entry.
func (r *DeviceRepo) Update(ctx context.Context, id uuid.UUID, in DeviceInput, actor *uuid.UUID) (*models.Device, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	const q = `UPDATE devices
	           SET name=$1, serial_number=$2, category_id=$3, location_id=$4,
	               assigned_to=$5, status=$6, description=$7, updated_at=now()
	           WHERE id=$8`
	tag, err := tx.Exec(ctx, q,
		in.Name, in.SerialNumber, in.CategoryID, in.LocationID, in.AssignedTo, in.Status, in.Description, id,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}

	if err := insertLogTx(ctx, tx, id, actor, "updated", "device updated"); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

// SetImageKey updates only the image_key column and logs the change.
func (r *DeviceRepo) SetImageKey(ctx context.Context, id uuid.UUID, key string, actor *uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `UPDATE devices SET image_key=$1, updated_at=now() WHERE id=$2`, key, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := insertLogTx(ctx, tx, id, actor, "image_uploaded", "device image uploaded"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Delete removes a device (logs cascade via FK).
func (r *DeviceRepo) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM devices WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func insertLogTx(ctx context.Context, tx pgx.Tx, deviceID uuid.UUID, userID *uuid.UUID, action, note string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO device_logs (device_id, user_id, action, note) VALUES ($1, $2, $3, $4)`,
		deviceID, userID, action, note,
	)
	return err
}

// RecentLogs returns the most recent device logs with joined names.
func (r *DeviceRepo) RecentLogs(ctx context.Context, limit int) ([]models.DeviceLog, error) {
	if limit < 1 || limit > 100 {
		limit = 10
	}
	const q = `
		SELECT dl.id, dl.device_id, dl.user_id, dl.action, dl.note, dl.created_at,
		       d.name AS device_name, u.username AS username
		FROM device_logs dl
		LEFT JOIN devices d ON d.id = dl.device_id
		LEFT JOIN users u ON u.id = dl.user_id
		ORDER BY dl.created_at DESC
		LIMIT $1`
	rows, err := r.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.DeviceLog, 0)
	for rows.Next() {
		var l models.DeviceLog
		if err := rows.Scan(
			&l.ID, &l.DeviceID, &l.UserID, &l.Action, &l.Note, &l.CreatedAt,
			&l.DeviceName, &l.Username,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
