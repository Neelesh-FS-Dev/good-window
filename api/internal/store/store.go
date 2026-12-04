// Package store is the PostgreSQL repository. All SQL is parameterized.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"goodwind/api/internal/domain"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

// DBTX is satisfied by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store owns the pool. Repo is a view over either the pool or a transaction.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects and verifies the pool.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Pool exposes the pool for migrations and readiness checks.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// Close releases all connections.
func (s *Store) Close() { s.pool.Close() }

// Repo returns a repository bound to the pool.
func (s *Store) Repo() *Repo { return &Repo{db: s.pool} }

// InTx runs fn in a transaction. The transaction is rolled back if fn returns an error.
func (s *Store) InTx(ctx context.Context, fn func(r *Repo) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(&Repo{db: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Repo groups every query. Methods are safe to call from any goroutine.
type Repo struct {
	db DBTX
}

// isUniqueViolation maps PostgreSQL unique-constraint errors to ErrConflict.
func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case isUniqueViolation(err):
		return ErrConflict
	}
	return err
}

// ---- users and tokens -----------------------------------------------------

func (r *Repo) CreateUser(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := r.db.QueryRow(ctx,
		`INSERT INTO users (id) VALUES ($1) RETURNING id, created_at`, id,
	).Scan(&u.ID, &u.CreatedAt)
	return u, mapErr(err)
}

func (r *Repo) GetUser(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := r.db.QueryRow(ctx,
		`SELECT id, created_at FROM users WHERE id = $1 AND deleted_at IS NULL`, id,
	).Scan(&u.ID, &u.CreatedAt)
	return u, mapErr(err)
}

// LockUser takes a row lock so per-user limits are checked and enforced atomically.
func (r *Repo) LockUser(ctx context.Context, id uuid.UUID) error {
	var got uuid.UUID
	return mapErr(r.db.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&got))
}

func (r *Repo) DeleteUser(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type RefreshRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	FamilyID  uuid.UUID
	ExpiresAt time.Time
	UsedAt    *time.Time
	RevokedAt *time.Time
}

func (r *Repo) InsertRefreshToken(ctx context.Context, userID, familyID uuid.UUID, hash []byte, expires time.Time) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		uuid.New(), userID, familyID, hash, expires)
	return mapErr(err)
}

// LockRefreshToken selects a refresh token by hash and locks it for rotation.
func (r *Repo) LockRefreshToken(ctx context.Context, hash []byte) (RefreshRow, error) {
	var row RefreshRow
	err := r.db.QueryRow(ctx,
		`SELECT id, user_id, family_id, expires_at, used_at, revoked_at
		   FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, hash,
	).Scan(&row.ID, &row.UserID, &row.FamilyID, &row.ExpiresAt, &row.UsedAt, &row.RevokedAt)
	return row, mapErr(err)
}

// MarkRefreshUsed records use at the caller's time, so the service and the grace-window
// check share one clock.
func (r *Repo) MarkRefreshUsed(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE refresh_tokens SET used_at = $2 WHERE id = $1`, id, at)
	return err
}

func (r *Repo) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		  WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
	return err
}

// RevokeByHash revokes the family of one refresh token (logout).
func (r *Repo) RevokeByHash(ctx context.Context, hash []byte) error {
	_, err := r.db.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		  WHERE family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash = $1)
		    AND revoked_at IS NULL`, hash)
	return err
}

// PruneRefreshTokens deletes tokens that expired before the cutoff.
func (r *Repo) PruneRefreshTokens(ctx context.Context, before time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
