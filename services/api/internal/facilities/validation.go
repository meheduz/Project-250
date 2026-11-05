package facilities

import "strings"

func NormalizeName(value string) string { return strings.TrimSpace(value) }
func NormalizeCode(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }
