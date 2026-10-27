package jobs

import (
	"campusflow/services/scheduler/domain"
	"errors"
)

type ConstraintReport struct {
	Valid   bool
	Errors  []string
	Checked int
}

func CheckRequest(request Request) ConstraintReport {
	report := ConstraintReport{Valid: true}
	if request.TermID <= 0 {
		report.Valid = false
		report.Errors = append(report.Errors, "term is required")
	}
	if len(request.Offerings) == 0 {
		report.Valid = false
		report.Errors = append(report.Errors, "offerings are required")
	}
	if len(request.Slots) == 0 {
		report.Valid = false
		report.Errors = append(report.Errors, "slots are required")
	}
	for _, slot := range request.Slots {
		report.Checked++
		if slot.Weekday < 1 || slot.Weekday > 7 {
			report.Valid = false
			report.Errors = append(report.Errors, "weekday is invalid")
		}
		if slot.End <= slot.Start {
			report.Valid = false
			report.Errors = append(report.Errors, "slot range is invalid")
		}
		if slot.RoomID <= 0 {
			report.Valid = false
			report.Errors = append(report.Errors, "room is required")
		}
	}
	return report
}
func CheckOfferingDuplicates(offerings []domain.Offering) error {
	seen := map[int64]bool{}
	for _, item := range offerings {
		if item.ID <= 0 || seen[item.ID] {
			return errors.New("offering identity is duplicated or invalid")
		}
		seen[item.ID] = true
	}
	return nil
}
func CheckSlotDuplicates(slots []domain.Slot) error {
	for i, first := range slots {
		for j := i + 1; j < len(slots); j++ {
			if domain.Overlaps(first, slots[j]) && first.RoomID == slots[j].RoomID {
				return errors.New("room slot is duplicated")
			}
		}
	}
	return nil
}
func FeasibilityReport(request Request) ConstraintReport {
	report := CheckRequest(request)
	if err := CheckOfferingDuplicates(request.Offerings); err != nil {
		report.Valid = false
		report.Errors = append(report.Errors, err.Error())
	}
	if err := CheckSlotDuplicates(request.Slots); err != nil {
		report.Valid = false
		report.Errors = append(report.Errors, err.Error())
	}
	return report
}
func IsFeasible(request Request) bool         { return FeasibilityReport(request).Valid }
func CountErrors(report ConstraintReport) int { return len(report.Errors) }
func HasError(report ConstraintReport, expected string) bool {
	for _, item := range report.Errors {
		if item == expected {
			return true
		}
	}
	return false
}
func HasRoom(request Request, roomID int64) bool {
	for _, slot := range request.Slots {
		if slot.RoomID == roomID {
			return true
		}
	}
	return false
}
func Weekdays(request Request) map[int]bool {
	result := map[int]bool{}
	for _, slot := range request.Slots {
		result[slot.Weekday] = true
	}
	return result
}
