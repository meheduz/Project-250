package academic

import (
	"context"
	"errors"
	"strings"
	"sync"
)

var ErrNotFound = errors.New("academic record not found")
var ErrDuplicate = errors.New("academic record already exists")
var ErrInvalid = errors.New("academic record is invalid")

type Department struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}
type Program struct {
	ID           int64  `json:"id"`
	DepartmentID int64  `json:"department_id"`
	Name         string `json:"name"`
	Code         string `json:"code"`
}
type Course struct {
	ID           int64   `json:"id"`
	DepartmentID int64   `json:"department_id"`
	Code         string  `json:"code"`
	Title        string  `json:"title"`
	Credits      float64 `json:"credits"`
	RequiresLab  bool    `json:"requires_lab"`
}
type Section struct {
	ID           int64  `json:"id"`
	ProgramID    int64  `json:"program_id"`
	Name         string `json:"name"`
	Semester     int    `json:"semester"`
	StudentCount int    `json:"student_count"`
}

type Catalog struct {
	mu          sync.RWMutex
	next        int64
	departments map[int64]Department
	programs    map[int64]Program
	courses     map[int64]Course
	sections    map[int64]Section
}

func NewCatalog() *Catalog {
	return &Catalog{departments: map[int64]Department{}, programs: map[int64]Program{}, courses: map[int64]Course{}, sections: map[int64]Section{}}
}
func (c *Catalog) id() int64      { c.next++; return c.next }
func clean(value string) string   { return strings.TrimSpace(value) }
func validCode(value string) bool { value = clean(value); return len(value) >= 2 && len(value) <= 20 }

func (c *Catalog) AddDepartment(_ context.Context, name, code string) (Department, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	name, code = clean(name), strings.ToUpper(clean(code))
	if name == "" || !validCode(code) {
		return Department{}, ErrInvalid
	}
	for _, item := range c.departments {
		if item.Code == code {
			return Department{}, ErrDuplicate
		}
	}
	item := Department{ID: c.id(), Name: name, Code: code}
	c.departments[item.ID] = item
	return item, nil
}
func (c *Catalog) GetDepartment(_ context.Context, id int64) (Department, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	item, ok := c.departments[id]
	if !ok {
		return Department{}, ErrNotFound
	}
	return item, nil
}
func (c *Catalog) ListDepartments(_ context.Context) []Department {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := make([]Department, 0, len(c.departments))
	for _, item := range c.departments {
		result = append(result, item)
	}
	return result
}
func (c *Catalog) AddProgram(_ context.Context, departmentID int64, name, code string) (Program, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.departments[departmentID]; !ok {
		return Program{}, ErrNotFound
	}
	name, code = clean(name), strings.ToUpper(clean(code))
	if name == "" || !validCode(code) {
		return Program{}, ErrInvalid
	}
	for _, item := range c.programs {
		if item.Code == code {
			return Program{}, ErrDuplicate
		}
	}
	item := Program{ID: c.id(), DepartmentID: departmentID, Name: name, Code: code}
	c.programs[item.ID] = item
	return item, nil
}
func (c *Catalog) GetProgram(_ context.Context, id int64) (Program, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	item, ok := c.programs[id]
	if !ok {
		return Program{}, ErrNotFound
	}
	return item, nil
}
func (c *Catalog) AddCourse(_ context.Context, departmentID int64, code, title string, credits float64, lab bool) (Course, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.departments[departmentID]; !ok {
		return Course{}, ErrNotFound
	}
	code, title = strings.ToUpper(clean(code)), clean(title)
	if !validCode(code) || title == "" || credits <= 0 {
		return Course{}, ErrInvalid
	}
	for _, item := range c.courses {
		if item.Code == code {
			return Course{}, ErrDuplicate
		}
	}
	item := Course{ID: c.id(), DepartmentID: departmentID, Code: code, Title: title, Credits: credits, RequiresLab: lab}
	c.courses[item.ID] = item
	return item, nil
}
func (c *Catalog) GetCourse(_ context.Context, id int64) (Course, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	item, ok := c.courses[id]
	if !ok {
		return Course{}, ErrNotFound
	}
	return item, nil
}
func (c *Catalog) AddSection(_ context.Context, programID int64, name string, semester, students int) (Section, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.programs[programID]; !ok {
		return Section{}, ErrNotFound
	}
	name = clean(name)
	if name == "" || semester <= 0 || students <= 0 {
		return Section{}, ErrInvalid
	}
	item := Section{ID: c.id(), ProgramID: programID, Name: name, Semester: semester, StudentCount: students}
	c.sections[item.ID] = item
	return item, nil
}
func (c *Catalog) GetSection(_ context.Context, id int64) (Section, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	item, ok := c.sections[id]
	if !ok {
		return Section{}, ErrNotFound
	}
	return item, nil
}
func (c *Catalog) CoursesForDepartment(_ context.Context, departmentID int64) []Course {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := []Course{}
	for _, item := range c.courses {
		if item.DepartmentID == departmentID {
			result = append(result, item)
		}
	}
	return result
}
func (c *Catalog) ProgramsForDepartment(_ context.Context, departmentID int64) []Program {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := []Program{}
	for _, item := range c.programs {
		if item.DepartmentID == departmentID {
			result = append(result, item)
		}
	}
	return result
}
func (c *Catalog) SectionsForProgram(_ context.Context, programID int64) []Section {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := []Section{}
	for _, item := range c.sections {
		if item.ProgramID == programID {
			result = append(result, item)
		}
	}
	return result
}
