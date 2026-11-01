package audit

import (
	"context"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	ID         int64             `json:"id"`
	ActorID    string            `json:"actor_id"`
	Action     string            `json:"action"`
	Resource   string            `json:"resource"`
	ResourceID string            `json:"resource_id"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
}
type Filter struct {
	ActorID    string
	Action     string
	Resource   string
	ResourceID string
	Limit      int
}
type Service struct {
	mu      sync.RWMutex
	next    int64
	entries []Entry
}

func NewService() *Service { return &Service{} }
func (s *Service) Record(_ context.Context, actor, action, resource, resourceID string, metadata map[string]string) Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	copyMetadata := map[string]string{}
	for key, value := range metadata {
		copyMetadata[key] = value
	}
	item := Entry{ID: s.next, ActorID: strings.TrimSpace(actor), Action: strings.TrimSpace(action), Resource: strings.TrimSpace(resource), ResourceID: strings.TrimSpace(resourceID), Metadata: copyMetadata, CreatedAt: time.Now().UTC()}
	s.entries = append(s.entries, item)
	return item
}
func (s *Service) Get(_ context.Context, id int64) (Entry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.entries {
		if item.ID == id {
			return item, true
		}
	}
	return Entry{}, false
}
func (s *Service) List(_ context.Context, filter Filter) []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []Entry{}
	for index := len(s.entries) - 1; index >= 0; index-- {
		item := s.entries[index]
		if filter.ActorID != "" && item.ActorID != filter.ActorID {
			continue
		}
		if filter.Action != "" && item.Action != filter.Action {
			continue
		}
		if filter.Resource != "" && item.Resource != filter.Resource {
			continue
		}
		if filter.ResourceID != "" && item.ResourceID != filter.ResourceID {
			continue
		}
		result = append(result, item)
		if filter.Limit > 0 && len(result) >= filter.Limit {
			break
		}
	}
	return result
}
func (s *Service) Count() int { s.mu.RLock(); defer s.mu.RUnlock(); return len(s.entries) }
