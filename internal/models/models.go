package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Role enum for users.
const (
	RoleAdmin  = "admin"
	RoleStaff  = "staff"
	RoleViewer = "viewer"
)

// Device status enum.
const (
	StatusActive      = "active"
	StatusInactive    = "inactive"
	StatusMaintenance = "maintenance"
	StatusRetired     = "retired"
)

// User represents an application user.
type User struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Category groups devices.
type Category struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// Location is a physical place where devices live.
type Location struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Building  string    `json:"building"`
	Floor     string    `json:"floor"`
	CreatedAt time.Time `json:"created_at"`
}

// Device is the central managed entity.
type Device struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	SerialNumber string     `json:"serial_number"`
	CategoryID   uuid.UUID  `json:"category_id"`
	LocationID   *uuid.UUID `json:"location_id"`
	AssignedTo   *uuid.UUID `json:"assigned_to"`
	Status       string     `json:"status"`
	ImageKey     *string    `json:"image_key"`
	Description  string     `json:"description"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	// Optional joined fields for read responses.
	CategoryName *string `json:"category_name,omitempty"`
	LocationName *string `json:"location_name,omitempty"`
	AssignedName *string `json:"assigned_to_name,omitempty"`
}

// DeviceLog records an action performed against a device.
type DeviceLog struct {
	ID        uuid.UUID  `json:"id"`
	DeviceID  uuid.UUID  `json:"device_id"`
	UserID    *uuid.UUID `json:"user_id"`
	Action    string     `json:"action"`
	Note      string     `json:"note"`
	CreatedAt time.Time  `json:"created_at"`

	DeviceName *string `json:"device_name,omitempty"`
	Username   *string `json:"username,omitempty"`
}

// Topology represents a device network topology graph for the node editor.
type Topology struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Graph       json.RawMessage `json:"graph"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}
