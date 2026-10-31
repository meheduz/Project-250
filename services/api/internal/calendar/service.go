package calendar

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrNotFound = errors.New("academic term not found")
var ErrInvalid = errors.New("academic term is invalid")
var ErrOverlap = errors.New("academic term overlaps an existing term")

type Term struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	StartsOn time.Time `json:"starts_on"`
	EndsOn   time.Time `json:"ends_on"`
	Active   bool      `json:"active"`
}
type Event struct {
	ID     int64     `json:"id"`
	TermID int64     `json:"term_id"`
	Name   string    `json:"name"`
	Date   time.Time `json:"date"`
	Kind   string    `json:"kind"`
}
type Service struct {
	mu     sync.RWMutex
	next   int64
	terms  map[int64]Term
	events map[int64]Event
}

func NewService() *Service { return &Service{terms: map[int64]Term{}, events: map[int64]Event{}} }
func (s *Service) AddTerm(_ context.Context, name string, start, end time.Time) (Term, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" || !end.After(start) {
		return Term{}, ErrInvalid
	}
	for _, item := range s.terms {
		if start.Before(item.EndsOn) && item.StartsOn.Before(end) {
			return Term{}, ErrOverlap
		}
	}
	s.next++
	item := Term{ID: s.next, Name: name, StartsOn: start, EndsOn: end}
	s.terms[item.ID] = item
	return item, nil
}
func (s *Service) GetTerm(_ context.Context, id int64) (Term, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.terms[id]
	if !ok {
		return Term{}, ErrNotFound
	}
	return item, nil
}
func (s *Service) ListTerms(_ context.Context) []Term {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Term{}
	for _, item := range s.terms {
		result = append(result, item)
	}
	return result
}
func (s *Service) SetActive(_ context.Context, id int64) (Term, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	selected, ok := s.terms[id]
	if !ok {
		return Term{}, ErrNotFound
	}
	for key, item := range s.terms {
		item.Active = key == id
		s.terms[key] = item
	}
	selected.Active = true
	return selected, nil
}
func (s *Service) ActiveTerm(_ context.Context) (Term, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.terms {
		if item.Active {
			return item, nil
		}
	}
	return Term{}, ErrNotFound
}
func (s *Service) AddEvent(_ context.Context, termID int64, name, kind string, date time.Time) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	term, ok := s.terms[termID]
	if !ok {
		return Event{}, ErrNotFound
	}
	if name == "" || kind == "" || date.Before(term.StartsOn) || date.After(term.EndsOn) {
		return Event{}, ErrInvalid
	}
	s.next++
	item := Event{ID: s.next, TermID: termID, Name: name, Kind: kind, Date: date}
	s.events[item.ID] = item
	return item, nil
}
func (s *Service) Events(_ context.Context, termID int64) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Event{}
	for _, item := range s.events {
		if item.TermID == termID {
			result = append(result, item)
		}
	}
	return result
}
