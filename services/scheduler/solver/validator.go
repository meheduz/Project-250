package solver

import "campusflow/services/scheduler/domain"

func Valid(candidate domain.Slot, occupied []domain.Slot) bool {
	for _, existing := range occupied {
		if domain.Overlaps(candidate, existing) {
			return false
		}
	}
	return true
}
