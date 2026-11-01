package audit

import (
	"context"
	"testing"
)

func TestRecordAndGet(t *testing.T) {
	service := NewService()
	item := service.Record(context.Background(), "user-1", "create", "course", "course-1", map[string]string{"source": "api"})
	if item.ID != 1 || item.ActorID != "user-1" || item.Metadata["source"] != "api" {
		t.Fatalf("unexpected audit entry: %+v", item)
	}
	loaded, ok := service.Get(context.Background(), item.ID)
	if !ok || loaded.ResourceID != "course-1" {
		t.Fatal("entry was not loaded")
	}
}
func TestListFiltersNewestFirst(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	service.Record(ctx, "u1", "create", "course", "1", nil)
	service.Record(ctx, "u2", "update", "room", "2", nil)
	service.Record(ctx, "u1", "delete", "course", "3", nil)
	result := service.List(ctx, Filter{ActorID: "u1"})
	if len(result) != 2 || result[0].Action != "delete" {
		t.Fatalf("unexpected result: %+v", result)
	}
	result = service.List(ctx, Filter{Resource: "room"})
	if len(result) != 1 || result[0].ResourceID != "2" {
		t.Fatal("resource filter failed")
	}
}
func TestListLimitAndMissing(t *testing.T) {
	service := NewService()
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		service.Record(ctx, "u", "read", "user", "x", nil)
	}
	if len(service.List(ctx, Filter{Limit: 2})) != 2 {
		t.Fatal("limit was ignored")
	}
	if _, ok := service.Get(ctx, 99); ok {
		t.Fatal("missing entry found")
	}
	if service.Count() != 5 {
		t.Fatal("count is wrong")
	}
}
func TestMetadataIsCopied(t *testing.T) {
	service := NewService()
	metadata := map[string]string{"key": "before"}
	item := service.Record(context.Background(), "u", "update", "user", "1", metadata)
	metadata["key"] = "after"
	if item.Metadata["key"] != "before" {
		t.Fatal("metadata was not copied")
	}
}
