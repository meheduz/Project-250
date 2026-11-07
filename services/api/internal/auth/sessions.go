package auth

import (
	"context"
	"errors"
	"sync"
	"time"

	"campusflow/services/api/internal/store/dbgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// SessionStore remembers revoked tokens and failed logins. maxFailures
// failures lock an email until the time given with the last one.
type SessionStore interface {
	LockedUntil(ctx context.Context, email string) (time.Time, error)
	RecordFailure(ctx context.Context, email string, lockUntil time.Time) error
	ClearFailures(ctx context.Context, email string) error
	Revoke(ctx context.Context, tokenID string, expires time.Time) error
	IsRevoked(ctx context.Context, tokenID string) (bool, error)
}

type failure struct {
	count int
	until time.Time
}

// MemorySessions forgets everything on restart.
type MemorySessions struct {
	mu       sync.Mutex
	failures map[string]failure
	revoked  map[string]time.Time
}

func NewMemorySessions() *MemorySessions {
	return &MemorySessions{failures: map[string]failure{}, revoked: map[string]time.Time{}}
}

func (m *MemorySessions) LockedUntil(_ context.Context, email string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.failures[email].until, nil
}

func (m *MemorySessions) RecordFailure(_ context.Context, email string, lockUntil time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item := m.failures[email]
	item.count++
	if item.count >= maxFailures {
		item.count, item.until = 0, lockUntil
	}
	m.failures[email] = item
	return nil
}

func (m *MemorySessions) ClearFailures(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.failures, email)
	return nil
}

func (m *MemorySessions) Revoke(_ context.Context, tokenID string, expires time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, until := range m.revoked {
		if !until.After(now) {
			delete(m.revoked, id)
		}
	}
	m.revoked[tokenID] = expires
	return nil
}

func (m *MemorySessions) IsRevoked(_ context.Context, tokenID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, revoked := m.revoked[tokenID]
	return revoked, nil
}

// PostgresSessions keeps session state across restarts and instances.
type PostgresSessions struct{ q *dbgen.Queries }

func NewPostgresSessions(db dbgen.DBTX) *PostgresSessions { return &PostgresSessions{q: dbgen.New(db)} }

func (p *PostgresSessions) LockedUntil(ctx context.Context, email string) (time.Time, error) {
	until, err := p.q.LockedUntil(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return until.Time, err
}

func (p *PostgresSessions) RecordFailure(ctx context.Context, email string, lockUntil time.Time) error {
	return p.q.RecordLoginFailure(ctx, dbgen.RecordLoginFailureParams{
		Email: email, MaxFailures: maxFailures, LockUntil: pgtype.Timestamptz{Time: lockUntil, Valid: true},
	})
}

func (p *PostgresSessions) ClearFailures(ctx context.Context, email string) error {
	return p.q.ClearLoginFailures(ctx, email)
}

func (p *PostgresSessions) Revoke(ctx context.Context, tokenID string, expires time.Time) error {
	if err := p.q.PruneRevokedTokens(ctx); err != nil {
		return err
	}
	return p.q.RevokeToken(ctx, dbgen.RevokeTokenParams{TokenID: tokenID, ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true}})
}

func (p *PostgresSessions) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	return p.q.IsRevoked(ctx, tokenID)
}
