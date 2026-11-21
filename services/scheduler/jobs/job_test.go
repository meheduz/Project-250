package jobs

import (
	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/solver"
	"context"
	"errors"
	"testing"
)

func request() Request {
	return Request{TermID: 1, Offerings: []domain.Offering{{ID: 1, FacultyID: "f1", SectionID: 1, RequiredSlots: 1}}, Slots: []domain.Slot{{Weekday: 1, Start: 8, End: 9, RoomID: 1}}}
}
func TestQueueAndRunJob(t *testing.T) {
	service := NewService(NewStore())
	job, err := service.Queue(request())
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != StatusQueued {
		t.Fatal("job should be queued")
	}
	completed, err := service.Run(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != StatusCompleted || len(completed.Result.Assignments) != 1 {
		t.Fatalf("unexpected result: %+v", completed)
	}
}
func TestInvalidQueueRequest(t *testing.T) {
	service := NewService(NewStore())
	cases := []Request{{}, {TermID: 1}, {TermID: 0, Offerings: request().Offerings, Slots: request().Slots}}
	for _, item := range cases {
		if _, err := service.Queue(item); err == nil {
			t.Fatal("invalid request was accepted")
		}
	}
}
func TestMissingJob(t *testing.T) {
	service := NewService(NewStore())
	if _, err := service.Get(99); err != ErrNotFound {
		t.Fatal("missing job should fail")
	}
	if _, err := service.Run(context.Background(), 99); err != ErrNotFound {
		t.Fatal("missing run should fail")
	}
}
func TestJobList(t *testing.T) {
	service := NewService(NewStore())
	if _, err := service.Queue(request()); err != nil {
		t.Fatal(err)
	}
	if len(service.List()) != 1 {
		t.Fatal("job list is wrong")
	}
}
func TestCancellationCompletesAsFailed(t *testing.T) {
	service := NewService(NewStore())
	job, _ := service.Queue(request())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := service.Run(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusFailed {
		t.Fatal("cancelled job should fail")
	}
}
func TestFailedSolutionIsRecorded(t *testing.T) {
	service := NewService(NewStore())
	input := request()
	input.Offerings = []domain.Offering{{ID: 1, FacultyID: "f", SectionID: 1, RequiredSlots: 1}, {ID: 2, FacultyID: "f", SectionID: 2, RequiredSlots: 1}}
	job, err := service.Queue(input)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Run(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusFailed {
		t.Fatal("unsatisfiable job should fail")
	}
}

func TestConstraintReport(t *testing.T) {
	report := CheckRequest(request())
	if !report.Valid || report.Checked != 1 || len(report.Errors) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	invalid := request()
	invalid.TermID = 0
	invalid.Slots[0].Weekday = 9
	report = CheckRequest(invalid)
	if report.Valid || len(report.Errors) < 2 {
		t.Fatal("invalid request was accepted")
	}
}

func TestDuplicateConstraints(t *testing.T) {
	input := request()
	input.Offerings = append(input.Offerings, input.Offerings[0])
	if CheckOfferingDuplicates(input.Offerings) == nil {
		t.Fatal("duplicate offering was accepted")
	}
	input.Slots = append(input.Slots, input.Slots[0])
	if CheckSlotDuplicates(input.Slots) == nil {
		t.Fatal("duplicate slot was accepted")
	}
}

func TestFeasibilityChecks(t *testing.T) {
	if !IsFeasible(request()) {
		t.Fatal("valid request is infeasible")
	}
	input := request()
	input.Slots[0].RoomID = 0
	if IsFeasible(input) {
		t.Fatal("invalid room was accepted")
	}
}

func TestJobStatusTransitions(t *testing.T) {
	store := NewStore()
	job, err := store.Create(request())
	if err != nil {
		t.Fatal(err)
	}
	running, err := store.Start(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if running.Status != StatusRunning || running.StartedAt == nil {
		t.Fatal("job did not start")
	}
	if _, err := store.Start(job.ID); err != ErrRunning {
		t.Fatal("running job was started twice")
	}
	completed, err := store.Complete(job.ID, solver.Result{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != StatusCompleted || completed.FinishedAt == nil {
		t.Fatal("job did not complete")
	}
}

func TestConstraintHelpers(t *testing.T) {
	report := CheckRequest(request())
	if CountErrors(report) != 0 || !HasRoom(request(), 1) || len(Weekdays(request())) != 1 {
		t.Fatal("constraint helpers returned incorrect results")
	}
}

func TestRequestCarriesLimits(t *testing.T) {
	request := Request{
		TermID:    1,
		Offerings: []domain.Offering{{ID: 1, FacultyID: "rahim", SectionID: 1, RequiredSlots: 2}},
		Slots:     []domain.Slot{{Weekday: 1, Start: 540, End: 600, RoomID: 1}, {Weekday: 2, Start: 540, End: 600, RoomID: 1}},
		Limits:    []domain.Workload{{FacultyID: "rahim", MaxSessions: 1}},
	}
	if got := request.SolverRequest().Limits; len(got) != 1 || got[0].MaxSessions != 1 {
		t.Fatalf("limits not passed to the solver: %+v", got)
	}
	if err := ValidateRequest(request); !errors.Is(err, ErrInvalid) {
		t.Fatalf("over the limit: %v", err)
	}
	request.Limits[0].MaxSessions = 2
	if err := ValidateRequest(request); err != nil {
		t.Fatalf("within the limit: %v", err)
	}
}
