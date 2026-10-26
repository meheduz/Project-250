package academic

import "strings"

func NormalizeName(value string) string { return strings.TrimSpace(value) }
func NormalizeCode(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }
func IsValidDepartmentName(value string) bool {
	value = NormalizeName(value)
	return len(value) >= 2 && len(value) <= 120
}
func IsValidProgramName(value string) bool {
	value = NormalizeName(value)
	return len(value) >= 2 && len(value) <= 120
}
func IsValidCourseTitle(value string) bool {
	value = NormalizeName(value)
	return len(value) >= 2 && len(value) <= 200
}
func IsValidCredits(value float64) bool  { return value > 0 && value <= 12 }
func IsValidSemester(value int) bool     { return value >= 1 && value <= 20 }
func IsValidStudentCount(value int) bool { return value > 0 && value <= 1000 }
func IsValidAcademicCode(value string) bool {
	value = NormalizeCode(value)
	return len(value) >= 2 && len(value) <= 20
}

type CatalogSummary struct {
	Departments int
	Programs    int
	Courses     int
	Sections    int
}

func (c *Catalog) Summary() CatalogSummary {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return CatalogSummary{Departments: len(c.departments), Programs: len(c.programs), Courses: len(c.courses), Sections: len(c.sections)}
}
func (c *Catalog) DepartmentExists(id int64) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.departments[id]
	return ok
}
func (c *Catalog) ProgramExists(id int64) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.programs[id]
	return ok
}
func (c *Catalog) CourseExists(id int64) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.courses[id]
	return ok
}
func (c *Catalog) SectionExists(id int64) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.sections[id]
	return ok
}

func ValidateDepartment(name, code string) bool {
	return IsValidDepartmentName(name) && IsValidAcademicCode(code)
}
func ValidateProgram(name, code string) bool {
	return IsValidProgramName(name) && IsValidAcademicCode(code)
}
func ValidateCourse(code, title string, credits float64) bool {
	return IsValidAcademicCode(code) && IsValidCourseTitle(title) && IsValidCredits(credits)
}
func ValidateSection(name string, semester, students int) bool {
	return NormalizeName(name) != "" && IsValidSemester(semester) && IsValidStudentCount(students)
}
