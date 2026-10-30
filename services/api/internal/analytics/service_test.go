package analytics

import (
	"context"
	"testing"
)

func TestRoomUtilization(t *testing.T) {
	service := NewService()
	service.SetRoomUsage([]RoomUsage{{Room: "A", BookedHours: 30, AvailableHours: 40}, {Room: "B", BookedHours: 20, AvailableHours: 40}})
	if got := service.RoomUtilization(context.Background()); got != 62.5 {
		t.Fatalf("expected 62.5, got %v", got)
	}
}
func TestFacultyUtilization(t *testing.T) {
	service := NewService()
	service.SetFacultyLoad([]FacultyLoad{{Faculty: "A", AssignedHours: 10, TargetHours: 12}, {Faculty: "B", AssignedHours: 8, TargetHours: 8}})
	if got := service.FacultyUtilization(context.Background()); got != 90 {
		t.Fatalf("expected 90, got %v", got)
	}
}
func TestTopRooms(t *testing.T) {
	service := NewService()
	service.SetRoomUsage([]RoomUsage{{Room: "Low", BookedHours: 1, AvailableHours: 10}, {Room: "High", BookedHours: 9, AvailableHours: 10}, {Room: "Mid", BookedHours: 5, AvailableHours: 10}})
	result := service.TopUtilizedRooms(context.Background(), 2)
	if len(result) != 2 || result[0] != "High" || result[1] != "Mid" {
		t.Fatalf("unexpected result: %+v", result)
	}
}
func TestTopRoomsLimit(t *testing.T) {
	service := NewService()
	service.SetRoomUsage([]RoomUsage{{Room: "A", BookedHours: 1, AvailableHours: 1}})
	if len(service.TopUtilizedRooms(context.Background(), 0)) != 1 {
		t.Fatal("zero limit should mean all")
	}
}
func TestFullReport(t *testing.T) {
	service := NewService()
	service.SetRoomUsage([]RoomUsage{{Room: "A", BookedHours: 10, AvailableHours: 20}})
	service.SetFacultyLoad([]FacultyLoad{{Faculty: "A", AssignedHours: 5, TargetHours: 10}})
	service.SetScheduleQuality(ScheduleQuality{Conflicts: 2, Published: 8, Drafts: 1, Utilization: 50})
	report := service.Report(context.Background())
	if report.RoomUtilization != 50 || report.FacultyUtilization != 50 || report.ScheduleQuality.Conflicts != 2 || len(report.TopRooms) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}
func TestZeroTotals(t *testing.T) {
	service := NewService()
	if service.RoomUtilization(context.Background()) != 0 || service.FacultyUtilization(context.Background()) != 0 {
		t.Fatal("zero totals should return zero")
	}
}
