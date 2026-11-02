package database

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
)

var ErrInvalidMigration = errors.New("invalid migration")
var ErrDuplicateMigration = errors.New("duplicate migration")

type Migration struct {
	Version int
	Name    string
	SQL     string
}
type Ledger struct {
	mu      sync.Mutex
	applied map[int]string
}

func NewLedger() *Ledger { return &Ledger{applied: map[int]string{}} }
func ValidateMigration(item Migration) error {
	if item.Version <= 0 || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.SQL) == "" {
		return ErrInvalidMigration
	}
	return nil
}
func SortMigrations(items []Migration) ([]Migration, error) {
	result := append([]Migration(nil), items...)
	for _, item := range result {
		if err := ValidateMigration(item); err != nil {
			return nil, err
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Version < result[j].Version })
	for i := 1; i < len(result); i++ {
		if result[i].Version == result[i-1].Version {
			return nil, ErrDuplicateMigration
		}
	}
	return result, nil
}
func (l *Ledger) Applied(_ context.Context) map[int]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := map[int]string{}
	for version, name := range l.applied {
		result[version] = name
	}
	return result
}
func (l *Ledger) Apply(_ context.Context, item Migration) error {
	if err := ValidateMigration(item); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if name, ok := l.applied[item.Version]; ok {
		if name != item.Name {
			return ErrDuplicateMigration
		}
		return nil
	}
	l.applied[item.Version] = item.Name
	return nil
}
func (l *Ledger) Pending(_ context.Context, items []Migration) ([]Migration, error) {
	sorted, err := SortMigrations(items)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	result := []Migration{}
	for _, item := range sorted {
		if _, ok := l.applied[item.Version]; !ok {
			result = append(result, item)
		}
	}
	return result, nil
}
func (l *Ledger) ApplyAll(ctx context.Context, items []Migration) error {
	pending, err := l.Pending(ctx, items)
	if err != nil {
		return err
	}
	for _, item := range pending {
		if err := l.Apply(ctx, item); err != nil {
			return err
		}
	}
	return nil
}
