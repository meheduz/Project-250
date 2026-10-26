package academic

import (
	"context"
	"testing"
)

func TestDepartmentLifecycle(t *testing.T) {
	catalog := NewCatalog()
	department, err := catalog.AddDepartment(context.Background(), " Computer Science ", "cse")
	if err != nil {
		t.Fatal(err)
	}
	if department.Name != "Computer Science" || department.Code != "CSE" {
		t.Fatalf("unexpected department: %+v", department)
	}
	loaded, err := catalog.GetDepartment(context.Background(), department.ID)
	if err != nil || loaded.ID != department.ID {
		t.Fatalf("unable to load department: %+v %v", loaded, err)
	}
	if len(catalog.ListDepartments(context.Background())) != 1 {
		t.Fatal("department list is incorrect")
	}
}

func TestDepartmentValidation(t *testing.T) {
	catalog := NewCatalog()
	invalid := [][2]string{{"", "CSE"}, {"Computer Science", ""}, {"Computer Science", "x"}}
	for _, input := range invalid {
		if _, err := catalog.AddDepartment(context.Background(), input[0], input[1]); err != ErrInvalid {
			t.Fatalf("expected invalid for %#v, got %v", input, err)
		}
	}
	if _, err := catalog.AddDepartment(context.Background(), "Computer Science", "CSE"); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.AddDepartment(context.Background(), "Computing", "cse"); err != ErrDuplicate {
		t.Fatalf("expected duplicate, got %v", err)
	}
}

func TestProgramRequiresDepartment(t *testing.T) {
	catalog := NewCatalog()
	if _, err := catalog.AddProgram(context.Background(), 99, "BSc", "BSC"); err != ErrNotFound {
		t.Fatalf("expected missing department, got %v", err)
	}
	department, _ := catalog.AddDepartment(context.Background(), "Science", "SCI")
	program, err := catalog.AddProgram(context.Background(), department.ID, "Physics", "PHY")
	if err != nil || program.DepartmentID != department.ID {
		t.Fatalf("unexpected program: %+v %v", program, err)
	}
	if len(catalog.ProgramsForDepartment(context.Background(), department.ID)) != 1 {
		t.Fatal("program relationship is missing")
	}
}

func TestCourseRules(t *testing.T) {
	catalog := NewCatalog()
	department, _ := catalog.AddDepartment(context.Background(), "Engineering", "ENG")
	course, err := catalog.AddCourse(context.Background(), department.ID, " cse-101 ", "Programming", 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if course.Code != "CSE-101" || course.Credits != 3 {
		t.Fatalf("unexpected course: %+v", course)
	}
	if _, err := catalog.AddCourse(context.Background(), department.ID, "CSE-101", "Duplicate", 3, false); err != ErrDuplicate {
		t.Fatalf("expected duplicate, got %v", err)
	}
	if _, err := catalog.AddCourse(context.Background(), department.ID, "CSE-102", "", 3, false); err != ErrInvalid {
		t.Fatalf("expected invalid title, got %v", err)
	}
	if _, err := catalog.AddCourse(context.Background(), department.ID, "CSE-103", "Invalid", 0, false); err != ErrInvalid {
		t.Fatalf("expected invalid credits, got %v", err)
	}
}

func TestSectionRulesAndRelationships(t *testing.T) {
	catalog := NewCatalog()
	department, _ := catalog.AddDepartment(context.Background(), "Business", "BUS")
	program, _ := catalog.AddProgram(context.Background(), department.ID, "BBA", "BBA")
	section, err := catalog.AddSection(context.Background(), program.ID, " A ", 1, 45)
	if err != nil {
		t.Fatal(err)
	}
	if section.Name != "A" || section.StudentCount != 45 {
		t.Fatalf("unexpected section: %+v", section)
	}
	if len(catalog.SectionsForProgram(context.Background(), program.ID)) != 1 {
		t.Fatal("section relationship is missing")
	}
}

func TestMissingRecords(t *testing.T) {
	catalog := NewCatalog()
	if _, err := catalog.GetDepartment(context.Background(), 1); err != ErrNotFound {
		t.Fatal("missing department should return not found")
	}
	if _, err := catalog.GetProgram(context.Background(), 1); err != ErrNotFound {
		t.Fatal("missing program should return not found")
	}
	if _, err := catalog.GetCourse(context.Background(), 1); err != ErrNotFound {
		t.Fatal("missing course should return not found")
	}
	if _, err := catalog.GetSection(context.Background(), 1); err != ErrNotFound {
		t.Fatal("missing section should return not found")
	}
}

func TestEmptyRelationshipQueries(t *testing.T) {
	catalog := NewCatalog()
	if len(catalog.CoursesForDepartment(context.Background(), 1)) != 0 {
		t.Fatal("unexpected courses")
	}
	if len(catalog.ProgramsForDepartment(context.Background(), 1)) != 0 {
		t.Fatal("unexpected programs")
	}
	if len(catalog.SectionsForProgram(context.Background(), 1)) != 0 {
		t.Fatal("unexpected sections")
	}
}

func TestValidationHelpers(t *testing.T) {
	if NormalizeName("  Name ") != "Name" {
		t.Fatal("name was not normalized")
	}
	if NormalizeCode(" cse ") != "CSE" {
		t.Fatal("code was not normalized")
	}
	if !IsValidDepartmentName("Science") || IsValidDepartmentName("x") {
		t.Fatal("department validation failed")
	}
	if !IsValidProgramName("Computer Science") || IsValidProgramName("") {
		t.Fatal("program validation failed")
	}
	if !IsValidCourseTitle("Algorithms") || IsValidCourseTitle("x") {
		t.Fatal("course validation failed")
	}
	if !IsValidCredits(3) || IsValidCredits(0) || IsValidCredits(13) {
		t.Fatal("credit validation failed")
	}
	if !IsValidSemester(1) || IsValidSemester(0) || IsValidSemester(21) {
		t.Fatal("semester validation failed")
	}
	if !IsValidStudentCount(1) || IsValidStudentCount(0) || IsValidStudentCount(1001) {
		t.Fatal("student validation failed")
	}
}

func TestCatalogSummaryAndExistence(t *testing.T) {
	catalog := NewCatalog()
	department, _ := catalog.AddDepartment(context.Background(), "Science", "SCI")
	program, _ := catalog.AddProgram(context.Background(), department.ID, "Physics", "PHY")
	course, _ := catalog.AddCourse(context.Background(), department.ID, "PHY-101", "Mechanics", 3, false)
	section, _ := catalog.AddSection(context.Background(), program.ID, "A", 1, 20)
	summary := catalog.Summary()
	if summary.Departments != 1 || summary.Programs != 1 || summary.Courses != 1 || summary.Sections != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if !catalog.DepartmentExists(department.ID) || !catalog.ProgramExists(program.ID) || !catalog.CourseExists(course.ID) || !catalog.SectionExists(section.ID) {
		t.Fatal("expected records to exist")
	}
	if catalog.DepartmentExists(99) || catalog.ProgramExists(99) || catalog.CourseExists(99) || catalog.SectionExists(99) {
		t.Fatal("unexpected record exists")
	}
}
