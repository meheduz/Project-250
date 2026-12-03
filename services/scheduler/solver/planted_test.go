package solver

import (
	"context"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"campusflow/services/scheduler/domain"
)

// plantedRequest builds a request around a timetable known to be valid:
// offerings are laid into a weekly grid without clashes, then only the
// offerings are given to the solver. A correct solver must always find a
// timetable for it.
func plantedRequest(seed int64, rooms, sections, teachers int, fill float64) Request {
	rng := rand.New(rand.NewSource(seed))
	var roomList []domain.Room
	var slots []domain.Slot
	for r := 1; r <= rooms; r++ {
		roomList = append(roomList, domain.Room{ID: int64(r), Capacity: 60})
		for day := 1; day <= 5; day++ {
			for period := 0; period < 6; period++ {
				slots = append(slots, domain.Slot{Weekday: day, Start: 480 + period*60, End: 540 + period*60, RoomID: int64(r)})
			}
		}
	}
	type key struct{ who, day, period int }
	section, teacher := map[key]bool{}, map[key]bool{}
	var offerings []domain.Offering
	id := int64(1)
	for r := 1; r <= rooms; r++ {
		for period := 0; period < 6; period++ {
			for _, days := range [][]int{{1, 3, 5}, {2, 4}} {
				if rng.Float64() > fill {
					continue
				}
				for try := 0; try < 50; try++ {
					s, f := rng.Intn(sections), rng.Intn(teachers)
					free := true
					for _, day := range days {
						if section[key{s, day, period}] || teacher[key{f, day, period}] {
							free = false
						}
					}
					if !free {
						continue
					}
					for _, day := range days {
						section[key{s, day, period}] = true
						teacher[key{f, day, period}] = true
					}
					offerings = append(offerings, domain.Offering{ID: id, FacultyID: fmt.Sprintf("t%d", f), SectionID: int64(s + 1), RequiredSlots: len(days), Students: 40})
					id++
					break
				}
			}
		}
	}
	return Request{Offerings: offerings, Slots: slots, Rooms: roomList}
}

// checkHardRules is an independent check of every hard rule.
func checkHardRules(t *testing.T, request Request, result Result) {
	t.Helper()
	offerings := request.offeringMap()
	count := map[int64]int{}
	for i, a := range result.Assignments {
		count[a.OfferingID]++
		for _, b := range result.Assignments[i+1:] {
			oa, ob := offerings[a.OfferingID], offerings[b.OfferingID]
			if a.OfferingID == b.OfferingID && a.Slot.Weekday == b.Slot.Weekday {
				t.Fatalf("offering %d has two sessions on day %d", a.OfferingID, a.Slot.Weekday)
			}
			if !domain.Overlaps(a.Slot, b.Slot) {
				continue
			}
			if a.Slot.RoomID == b.Slot.RoomID || SameFacultyConflict(oa, ob) || SameSectionConflict(oa, ob) {
				t.Fatalf("offerings %d and %d clash at %+v", a.OfferingID, b.OfferingID, a.Slot)
			}
		}
	}
	for _, o := range request.Offerings {
		if count[o.ID] != o.RequiredSlots {
			t.Fatalf("offering %d got %d sessions, want %d", o.ID, count[o.ID], o.RequiredSlots)
		}
	}
	if want := scoreWithPreferences(result.Assignments, offerings, request.Preferences) + roomPenalty(result.Assignments, offerings, request.roomMap()); result.Score != want {
		t.Fatalf("score %d, recomputed %d", result.Score, want)
	}
}

// TestSolvesEveryPlantedTimetable guards against the solver calling a
// solvable term infeasible, which the earlier step-capped search did for
// about one planted instance in five.
func TestSolvesEveryPlantedTimetable(t *testing.T) {
	sizes := []struct {
		rooms, sections, teachers int
		fill                      float64
	}{{3, 4, 6, 0.9}, {5, 8, 12, 0.9}, {8, 12, 20, 0.85}}
	for _, size := range sizes {
		for seed := int64(1); seed <= 10; seed++ {
			request := plantedRequest(seed, size.rooms, size.sections, size.teachers, size.fill)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			result, err := GenerateContext(ctx, request)
			cancel()
			if err != nil {
				t.Fatalf("rooms=%d sections=%d seed=%d: %v", size.rooms, size.sections, seed, err)
			}
			checkHardRules(t, request, result)
		}
	}
}

// TestProvesInfeasibility: three single-session offerings for one section
// and only two periods cannot fit, and the solver must say so, not give up.
func TestProvesInfeasibility(t *testing.T) {
	request := Request{Slots: []domain.Slot{{Weekday: 1, Start: 0, End: 1, RoomID: 1}, {Weekday: 1, Start: 1, End: 2, RoomID: 1}}}
	for i := int64(1); i <= 3; i++ {
		request.Offerings = append(request.Offerings, domain.Offering{ID: i, FacultyID: fmt.Sprint(i), SectionID: 1, RequiredSlots: 1})
	}
	if _, err := Generate(request); err != ErrNoSolution {
		t.Fatalf("err = %v, want ErrNoSolution", err)
	}
}

func TestTeachingDayPenalty(t *testing.T) {
	at := func(start, end int) Assignment {
		return Assignment{Slot: domain.Slot{Weekday: 1, Start: start, End: end}}
	}
	cases := []struct {
		name  string
		items []Assignment
		want  int
	}{
		{"two back to back", []Assignment{at(1, 2), at(2, 3)}, 0},
		{"three back to back", []Assignment{at(1, 2), at(2, 3), at(3, 4)}, 1},
		{"one idle gap", []Assignment{at(1, 2), at(4, 5)}, 1},
		{"unsorted input", []Assignment{at(4, 5), at(1, 2), at(2, 3)}, 1},
	}
	for _, c := range cases {
		if got := teachingDayPenalty(c.items); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
