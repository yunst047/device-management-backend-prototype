package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// ErrNotFound is returned when a session id does not resolve to a stored session.
var ErrNotFound = errors.New("session not found")

// Data is the payload stored in Redis for an authenticated session.
type Data struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
}

// Manager handles creation, lookup and deletion of sessions in Redis.
type Manager struct {
	rdb *redis.Client
	ttl time.Duration
}

// NewManager returns a session Manager.
func NewManager(rdb *redis.Client, ttl time.Duration) *Manager {
	return &Manager{rdb: rdb, ttl: ttl}
}

func key(id string) string { return "session:" + id }

// Create stores a new session and returns its id.
func (m *Manager) Create(ctx context.Context, data Data) (string, error) {
	id := uuid.NewString()
	payload, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("marshal session: %w", err)
	}
	if err := m.rdb.Set(ctx, key(id), payload, m.ttl).Err(); err != nil {
		return "", fmt.Errorf("store session: %w", err)
	}
	return id, nil
}

// Get loads a session by id.
func (m *Manager) Get(ctx context.Context, id string) (Data, error) {
	var data Data
	b, err := m.rdb.Get(ctx, key(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return data, ErrNotFound
	}
	if err != nil {
		return data, fmt.Errorf("get session: %w", err)
	}
	if err := json.Unmarshal(b, &data); err != nil {
		return data, fmt.Errorf("unmarshal session: %w", err)
	}
	return data, nil
}

// Delete removes a session.
func (m *Manager) Delete(ctx context.Context, id string) error {
	return m.rdb.Del(ctx, key(id)).Err()
}

// TTL exposes the configured session lifetime (used for cookie max-age).
func (m *Manager) TTL() time.Duration { return m.ttl }
