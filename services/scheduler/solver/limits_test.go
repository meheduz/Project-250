package solver

import (
	"strings"
	"testing"

	"campusflow/services/scheduler/domain"
)

func TestCheckLimits(t *testing.T) {
	var slots []domain.Slot
	for _, day := range []int{7, 1, 2} {
		for _, room := range []int64{1, 2} {
			slots = append(slots, domain.Slot{Weekday: day, Start: 540, End: 600, RoomID: room})
		}
	}
	request := Request{
		Offerings: []domain.Offering{
			{ID: 1, FacultyID: "rahim", SectionID: 1, RequiredSlots: 2},
			{ID: 2, FacultyID: "rahim", SectionID: 2, RequiredSlots: 1},
			{ID: 3, FacultyID: "nusrat", SectionID: 1, RequiredSlots: 1},
		},
		Slots: slots,
	}
	if err := ValidateRequest(request); err != nil {
		t.Fatalf("no limits: %v", err)
	}
	request.Limits = []domain.Workload{{FacultyID: "rahim", MaxSessions: 3}, {FacultyID: "nusrat", MaxSessions: 1}}
	if err := ValidateRequest(request); err != nil {
		t.Fatalf("within limits: %v", err)
	}
	request.Limits[0].MaxSessions = 2
	err := ValidateRequest(request)
	if err == nil || !strings.Contains(err.Error(), "faculty rahim needs 3 sessions a week, more than their limit of 2") {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := GenerateValidated(request); err == nil {
		t.Fatal("the generator ran a request over a limit")
	}
	request.Limits = []domain.Workload{{FacultyID: "rahim", MaxSessions: 0}}
	if err := ValidateRequest(request); err == nil {
		t.Fatal("a zero limit was accepted")
	}
	// A limit for someone without offerings is harmless.
	request.Limits = []domain.Workload{{FacultyID: "sadia", MaxSessions: 1}}
	if err := ValidateRequest(request); err != nil {
		t.Fatalf("unused limit: %v", err)
	}
	// Within limits, the generated timetable gives each teacher their sessions.
	request.Limits = []domain.Workload{{FacultyID: "rahim", MaxSessions: 3}, {FacultyID: "nusrat", MaxSessions: 1}}
	result, err := GenerateValidated(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Assignments) != 4 {
		t.Fatalf("assignments: %+v", result.Assignments)
	}
}
