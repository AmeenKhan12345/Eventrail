package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs account SQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool. The caller owns the pool and closes it.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const userColumns = `id, tenant_id, email, role, is_operator, created_at, updated_at, last_login_at, disabled_at`

// CreateOwnerWithTenant inserts a tenant and its owner user in one transaction.
// A duplicate email rolls everything back so no tenant row remains.
func (s *Store) CreateOwnerWithTenant(ctx context.Context, tenantName, email, passwordHash string) (User, Tenant, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, Tenant{}, fmt.Errorf("signup: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var tenant Tenant
	err = tx.QueryRow(ctx, `
		INSERT INTO tenants (name)
		VALUES ($1)
		RETURNING id, name, created_at, updated_at
	`, tenantName).Scan(&tenant.ID, &tenant.Name, &tenant.CreatedAt, &tenant.UpdatedAt)
	if err != nil {
		return User{}, Tenant{}, fmt.Errorf("signup tenant: %w", err)
	}

	user, err := scanUser(tx.QueryRow(ctx, `
		INSERT INTO users (tenant_id, email, password_hash, role)
		VALUES ($1, $2, $3, 'owner')
		RETURNING `+userColumns,
		tenant.ID, email, passwordHash))
	if err != nil {
		return User{}, Tenant{}, wrapErr("signup user", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, Tenant{}, fmt.Errorf("signup: %w", err)
	}
	return user, tenant, nil
}

// GetByEmail returns the user row for a normalized email, including password hash.
func (s *Store) GetByEmail(ctx context.Context, email string) (User, string, error) {
	var user User
	var passwordHash string
	err := s.pool.QueryRow(ctx, `
		SELECT `+userColumns+`, password_hash
		FROM users
		WHERE email = $1
	`, email).Scan(
		&user.ID,
		&user.TenantID,
		&user.Email,
		&user.Role,
		&user.IsOperator,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.LastLoginAt,
		&user.DisabledAt,
		&passwordHash,
	)
	if err != nil {
		return User{}, "", wrapErr("get user by email", err)
	}
	return user, passwordHash, nil
}

// TouchLastLogin sets last_login_at to now for the user.
func (s *Store) TouchLastLogin(ctx context.Context, userID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users
		SET last_login_at = now(), updated_at = now()
		WHERE id = $1
	`, userID)
	if err != nil {
		return fmt.Errorf("touch last login: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateSession inserts a session row.
func (s *Store) CreateSession(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time, userAgent string) (Session, error) {
	var session Session
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at, user_agent)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, token_hash, created_at, expires_at, user_agent
	`, userID, tokenHash, expiresAt, userAgent).Scan(
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&session.CreatedAt,
		&session.ExpiresAt,
		&session.UserAgent,
	)
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	return session, nil
}

// GetSessionByTokenHash returns a non-expired session for the token hash.
func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error) {
	var session Session
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, token_hash, created_at, expires_at, user_agent
		FROM sessions
		WHERE token_hash = $1
		  AND expires_at > now()
	`, tokenHash).Scan(
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&session.CreatedAt,
		&session.ExpiresAt,
		&session.UserAgent,
	)
	if err != nil {
		return Session{}, wrapErr("get session", err)
	}
	return session, nil
}

// DeleteSessionByTokenHash removes the session row for the token hash.
func (s *Store) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// CountTenants is used by tests to assert signup rollbacks.
func (s *Store) CountTenants(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM tenants`).Scan(&n)
	return n, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (User, error) {
	var user User
	err := row.Scan(
		&user.ID,
		&user.TenantID,
		&user.Email,
		&user.Role,
		&user.IsOperator,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.LastLoginAt,
		&user.DisabledAt,
	)
	return user, err
}

// SetOperatorByEmail sets users.is_operator for the normalized email.
// Returns ErrNotFound when no user has that email.
func (s *Store) SetOperatorByEmail(ctx context.Context, email string, isOperator bool) (User, error) {
	user, err := scanUser(s.pool.QueryRow(ctx, `
		UPDATE users
		SET is_operator = $2,
		    updated_at = now()
		WHERE email = $1
		RETURNING `+userColumns,
		email, isOperator))
	if err != nil {
		return User{}, wrapErr("set operator", err)
	}
	return user, nil
}

func wrapErr(action string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Conflict("email already registered")
	}
	return fmt.Errorf("%s: %w", action, err)
}
