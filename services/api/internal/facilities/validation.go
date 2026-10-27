package facilities

import "strings"

func NormalizeName(value string) string { return strings.TrimSpace(value) }
func NormalizeCode(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }
func ValidName(value string) bool {
	value = NormalizeName(value)
	return len(value) >= 2 && len(value) <= 120
}
func ValidCode(value string) bool {
	value = NormalizeCode(value)
	return len(value) >= 2 && len(value) <= 20
}
func ValidCapacity(value int) bool         { return value > 0 && value <= 10000 }
func ValidTimeRange(start, end int64) bool { return end > start }
func (s *Service) ActiveCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, item := range s.facilities {
		if item.Active {
			count++
		}
	}
	return count
}
func (s *Service) LaboratoryCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, item := range s.facilities {
		if item.Active && item.Laboratory {
			count++
		}
	}
	return count
}
