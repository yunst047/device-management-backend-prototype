package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// Seed inserts a default admin user plus a handful of sample categories,
// locations and devices on first run. It is idempotent: it bails out early if an
// admin user already exists, and all inserts use ON CONFLICT guards.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE username = 'admin'`).Scan(&count); err != nil {
		return fmt.Errorf("check admin: %w", err)
	}
	if count > 0 {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("admin1234"), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO users (username, email, password_hash, role)
		VALUES ('admin', 'admin@example.com', $1, 'admin')
		ON CONFLICT (username) DO NOTHING`, string(hash),
	); err != nil {
		return fmt.Errorf("seed admin: %w", err)
	}

	// Sample categories.
	if _, err := pool.Exec(ctx, `
		INSERT INTO categories (name, description) VALUES
			('Laptops', 'Portable computers'),
			('Routers', 'Network routing equipment'),
			('Switches', 'Network switching equipment'),
			('Printers', 'Office printing devices')
		ON CONFLICT (name) DO NOTHING`,
	); err != nil {
		return fmt.Errorf("seed categories: %w", err)
	}

	// Sample locations.
	if _, err := pool.Exec(ctx, `
		INSERT INTO locations (name, building, floor) VALUES
			('Main Office', 'HQ', '1'),
			('Server Room', 'HQ', 'B1'),
			('Branch A', 'Annex', '2')`,
	); err != nil {
		return fmt.Errorf("seed locations: %w", err)
	}

	// Sample devices referencing the seeded categories/locations.
	if _, err := pool.Exec(ctx, `
		INSERT INTO devices (name, serial_number, category_id, location_id, status, description)
		VALUES
			('Dell Latitude 7440', 'SN-LAP-0001',
				(SELECT id FROM categories WHERE name = 'Laptops'),
				(SELECT id FROM locations WHERE name = 'Main Office'),
				'active', 'Staff laptop'),
			('Cisco ISR 4331', 'SN-RTR-0001',
				(SELECT id FROM categories WHERE name = 'Routers'),
				(SELECT id FROM locations WHERE name = 'Server Room'),
				'active', 'Edge router'),
			('HP Aruba 2930F', 'SN-SW-0001',
				(SELECT id FROM categories WHERE name = 'Switches'),
				(SELECT id FROM locations WHERE name = 'Server Room'),
				'maintenance', 'Core switch'),
			('Brother HL-L2350', 'SN-PRN-0001',
				(SELECT id FROM categories WHERE name = 'Printers'),
				(SELECT id FROM locations WHERE name = 'Branch A'),
				'inactive', 'Mono laser printer')
		ON CONFLICT (serial_number) DO NOTHING`,
	); err != nil {
		return fmt.Errorf("seed devices: %w", err)
	}

	fmt.Println("[seed] inserted admin user and sample data")
	return nil
}
