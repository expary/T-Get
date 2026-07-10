package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
	DisplayName  string
	Status       int
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Ping(ctx context.Context) error {
	if err := r.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping user database: %w", err)
	}
	return nil
}

func (r *Repository) Count(ctx context.Context) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(id) FROM sys_user").Scan(&count); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return count, nil
}

func (r *Repository) Create(ctx context.Context, user *User) error {
	result, err := r.db.ExecContext(ctx,
		"INSERT INTO sys_user (username, password_hash, display_name, status) VALUES (?, ?, ?, ?)",
		user.Username, user.PasswordHash, user.DisplayName, user.Status,
	)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	user.ID, err = result.LastInsertId()
	if err != nil {
		return fmt.Errorf("read created user id: %w", err)
	}
	return nil
}

func (r *Repository) GetByUsername(ctx context.Context, username string) (*User, error) {
	user := new(User)
	err := r.db.QueryRowContext(ctx,
		"SELECT id, username, password_hash, display_name, status FROM sys_user WHERE username = ? LIMIT 1",
		username,
	).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.DisplayName, &user.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user by username: %w", err)
	}
	return user, nil
}

func (r *Repository) GetActiveByID(ctx context.Context, id int64) (*User, error) {
	user := new(User)
	err := r.db.QueryRowContext(ctx,
		"SELECT id, username, password_hash, display_name, status FROM sys_user WHERE id = ? AND status = 1 LIMIT 1",
		id,
	).Scan(&user.ID, &user.Username, &user.PasswordHash, &user.DisplayName, &user.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get active user: %w", err)
	}
	return user, nil
}
