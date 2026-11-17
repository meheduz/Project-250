package routine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"campusflow/services/api/internal/store/dbgen"
	"campusflow/services/scheduler/domain"
	"campusflow/services/scheduler/solver"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// fake is a Source for one section (7) taught in term 1, with student "s1"
// enrolled in it, teacher "t1" teaching it and teacher "t2" teaching elsewhere.
type fake struct{ published bool }

func (fake) RoutineSection(_ context.Context, id int64) (dbgen.RoutineSectionRow, error) {
	if id != 7 {
		return dbgen.RoutineSectionRow{}, pgx.ErrNoRows
	}
	return dbgen.RoutineSectionRow{ID: 7, Name: "A", Session: "2025-26", Semester: 1, ProgramCode: "CSE", ProgramName: "BSc in CSE", DepartmentName: "Computer Science and Engineering"}, nil
}

func (fake) RoutineTerm(_ context.Context, id int64) (dbgen.RoutineTermRow, error) {
	if id != 1 {
		return dbgen.RoutineTermRow{}, pgx.ErrNoRows
	}
	return dbgen.RoutineTermRow{ID: 1, Name: "Semester 1, 2027"}, nil
}

func (fake) RoutineOfferings(_ context.Context, arg dbgen.RoutineOfferingsParams) ([]dbgen.RoutineOfferingsRow, error) {
	if arg.SectionID != 7 || arg.TermID != 1 {
		return []dbgen.RoutineOfferingsRow{}, nil
	}
	return []dbgen.RoutineOfferingsRow{
		{ID: 1, CourseCode: "CSE101", CourseTitle: "Structured Programming", FacultyID: "t1", FacultyName: "Rahim Uddin"},
		{ID: 2, CourseCode: "EEE101", CourseTitle: "Electrical Circuits", FacultyID: "t3", FacultyName: "Nusrat Jahan"},
	}, nil
}

func (fake) RoutineRooms(_ context.Context, ids []int64) ([]dbgen.RoutineRoomsRow, error) {
	return []dbgen.RoutineRoomsRow{{ID: 10, Code: "IICT-101", Name: "IICT Room 101"}, {ID: 11, Code: "C-204", Name: "C Building 204"}}, nil
}

func (fake) RoutineStudentSection(_ context.Context, user string) (int64, error) {
	switch user {
	case "s1":
		return 7, nil
	case "s2":
		return 8, nil
	}
	return 0, pgx.ErrNoRows
}

func (fake) RoutineTaughtSections(_ context.Context, arg dbgen.RoutineTaughtSectionsParams) ([]dbgen.RoutineTaughtSectionsRow, error) {
	if arg.FacultyID == "t1" && arg.TermID == 1 {
		return []dbgen.RoutineTaughtSectionsRow{{ID: 7, Name: "A", Session: "2025-26", ProgramCode: "CSE"}}, nil
	}
	return []dbgen.RoutineTaughtSectionsRow{}, nil
}

func (f fake) GetPublishedTimetable(_ context.Context, term int64) (dbgen.Timetable, error) {
	if !f.published || term != 1 {
		return dbgen.Timetable{}, pgx.ErrNoRows
	}
	sessions, _ := json.Marshal([]solver.Assignment{
		{OfferingID: 1, Slot: domain.Slot{Weekday: 1, Start: 540, End: 600, RoomID: 10}},
		{OfferingID: 1, Slot: domain.Slot{Weekday: 7, Start: 600, End: 660, RoomID: 10}},
		{OfferingID: 2, Slot: domain.Slot{Weekday: 7, Start: 540, End: 600, RoomID: 11}},
		{OfferingID: 99, Slot: domain.Slot{Weekday: 2, Start: 540, End: 600, RoomID: 10}}, // another section's class
	})
	return dbgen.Timetable{ID: 3, TermID: 1, Status: "published", Sessions: sessions,
		PublishedAt: pgtype.Timestamptz{Time: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Valid: true}}, nil
}

func TestGetBuildsGridSundayFirst(t *testing.T) {
	service := NewService(fake{published: true})
	item, err := service.Get(context.Background(), "s1", "student", 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	if item.Section.Label != "CSE A (2025-26)" || item.Term.Name != "Semester 1, 2027" || len(item.Entries) != 3 {
		t.Fatalf("routine: %+v", item)
	}
	if len(item.Periods) != 2 || item.Periods[0] != (Period{540, 600}) || item.Periods[1] != (Period{600, 660}) {
		t.Fatalf("periods: %+v", item.Periods)
	}
	if len(item.Days) != 2 || item.Days[0].Name != "Sunday" || item.Days[1].Name != "Monday" {
		t.Fatalf("days: %+v", item.Days)
	}
	sunday := item.Days[0].Cells
	if len(sunday[0]) != 1 || sunday[0][0].CourseCode != "EEE101" || sunday[0][0].RoomCode != "C-204" || sunday[0][0].Teacher != "Nusrat Jahan" {
		t.Fatalf("Sunday 09:00: %+v", sunday[0])
	}
	if len(sunday[1]) != 1 || sunday[1][0].CourseCode != "CSE101" {
		t.Fatalf("Sunday 10:00: %+v", sunday[1])
	}
	if monday := item.Days[1].Cells; len(monday[0]) != 1 || len(monday[1]) != 0 {
		t.Fatalf("Monday: %+v", monday)
	}
}

func TestAccess(t *testing.T) {
	service := NewService(fake{published: true})
	ctx := context.Background()
	for _, test := range []struct {
		user, role string
		want       error
	}{
		{"s1", "student", nil},
		{"s2", "student", ErrForbidden}, // another section's student
		{"s3", "student", ErrForbidden}, // not enrolled anywhere
		{"t1", "faculty", nil},          // teaches the section
		{"t2", "faculty", ErrForbidden}, // teaches elsewhere
		{"m1", "facility_manager", ErrForbidden},
		{"a1", "department_admin", nil},
		{"h1", "hod", nil},
		{"x1", "super_admin", nil},
	} {
		if _, err := service.Get(ctx, test.user, test.role, 7, 1); !errors.Is(err, test.want) {
			t.Errorf("%s as %s: got %v, want %v", test.user, test.role, err, test.want)
		}
	}
	if _, err := service.Get(ctx, "a1", "super_admin", 8, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown section: %v", err)
	}
	if _, err := service.Get(ctx, "a1", "super_admin", 7, 2); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown term: %v", err)
	}
	if _, err := NewService(fake{}).Get(ctx, "s1", "student", 7, 1); !errors.Is(err, ErrNotPublished) {
		t.Errorf("unpublished: %v", err)
	}
	// Access is checked before saying whether anything is published.
	if _, err := NewService(fake{}).Get(ctx, "s2", "student", 7, 1); !errors.Is(err, ErrForbidden) {
		t.Errorf("unpublished, other section: %v", err)
	}
}

func TestChoices(t *testing.T) {
	service := NewService(fake{published: true})
	ctx := context.Background()
	for _, test := range []struct {
		user, role, want string
	}{
		{"s1", "student", "7:CSE A (2025-26)"},
		{"s3", "student", ""},
		{"t1", "faculty", "7:CSE A (2025-26)"},
		{"t2", "faculty", ""},
		{"m1", "facility_manager", ""},
	} {
		items, err := service.Choices(ctx, test.user, test.role, 1)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, item := range items {
			got = append(got, strconv.FormatInt(item.SectionID, 10)+":"+item.Label)
		}
		if strings.Join(got, ",") != test.want {
			t.Errorf("%s: got %v, want %q", test.user, got, test.want)
		}
	}
}

// checkPDF verifies the file's structure: header, trailer and that every
// cross-reference offset points at its object.
func checkPDF(t *testing.T, file []byte) {
	t.Helper()
	if !bytes.HasPrefix(file, []byte("%PDF-1.4\n")) || !bytes.HasSuffix(file, []byte("%%EOF\n")) {
		t.Fatal("missing PDF header or trailer")
	}
	start := regexp.MustCompile(`startxref\n(\d+)\n`).FindSubmatch(file)
	if start == nil {
		t.Fatal("no startxref")
	}
	xref, _ := strconv.Atoi(string(start[1]))
	if !bytes.HasPrefix(file[xref:], []byte("xref\n")) {
		t.Fatalf("startxref %d does not point at the xref table", xref)
	}
	entries := regexp.MustCompile(`(\d{10}) 00000 n `).FindAllSubmatch(file[xref:], -1)
	if len(entries) != 6 {
		t.Fatalf("xref has %d objects", len(entries))
	}
	for i, entry := range entries {
		offset, _ := strconv.Atoi(string(entry[1]))
		if want := strconv.Itoa(i+1) + " 0 obj"; !bytes.HasPrefix(file[offset:], []byte(want)) {
			t.Fatalf("object %d offset %d points at %q", i+1, offset, file[offset:offset+10])
		}
	}
	length := regexp.MustCompile(`/Length (\d+) >>\nstream\n`).FindSubmatchIndex(file)
	n, _ := strconv.Atoi(string(file[length[2]:length[3]]))
	if !bytes.HasPrefix(file[length[1]+n:], []byte("endstream")) {
		t.Fatal("stream length is wrong")
	}
}

func TestPDF(t *testing.T) {
	item, err := NewService(fake{published: true}).Get(context.Background(), "s1", "student", 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	file := PDF(item)
	checkPDF(t, file)
	for _, text := range []string{"Weekly routine: CSE A \\(2025-26\\)", "(Sunday)", "(CSE101)", "(C-204)", "(Nusrat Jahan)", "(09:00 - 10:00)"} {
		if !bytes.Contains(file, []byte(text)) {
			t.Errorf("PDF lacks %q", text)
		}
	}

	// Long and non-Latin text is shortened and replaced, not left to overflow.
	item.Days[0].Cells[0][0].Teacher = "অধ্যাপক " + strings.Repeat("Very Long Name ", 10)
	file = PDF(item)
	checkPDF(t, file)
	if !bytes.Contains(file, []byte("(??????? Very")) || !bytes.Contains(file, []byte("...)")) {
		t.Error("long or non-Latin teacher name was not handled")
	}

	empty := PDF(Routine{Section: Section{Label: "CSE B"}, Term: Term{Name: "T"}, Periods: []Period{}, Days: []Day{}})
	checkPDF(t, empty)
	if !bytes.Contains(empty, []byte("No classes are scheduled")) {
		t.Error("empty routine has no explanation")
	}
}

func TestHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("", func(c *gin.Context) {
		c.Set("user_id", c.GetHeader("X-User"))
		c.Set("role", c.GetHeader("X-Role"))
	})
	NewHandler(NewService(fake{published: true})).Routes(group)
	call := func(path, user, role string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("GET", path, nil)
		request.Header.Set("X-User", user)
		request.Header.Set("X-Role", role)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	if response := call("/sections/7/routine?term_id=1", "s1", "student"); response.Code != 200 || !strings.Contains(response.Body.String(), `"course_code":"CSE101"`) {
		t.Fatalf("routine: %d %s", response.Code, response.Body)
	}
	if response := call("/sections/7/routine", "s1", "student"); response.Code != http.StatusBadRequest {
		t.Fatalf("no term: %d", response.Code)
	}
	if response := call("/sections/7/routine?term_id=1", "s2", "student"); response.Code != http.StatusForbidden {
		t.Fatalf("other section: %d", response.Code)
	}
	if response := call("/sections/7/routine?term_id=2", "a1", "super_admin"); response.Code != http.StatusNotFound {
		t.Fatalf("unknown term: %d", response.Code)
	}
	response := call("/sections/7/routine/pdf?term_id=1", "t1", "faculty")
	if response.Code != 200 || response.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("pdf: %d %s", response.Code, response.Header())
	}
	if got := response.Header().Get("Content-Disposition"); got != `attachment; filename="routine-CSE_A_2025-26_-Semester_1_2027.pdf"` {
		t.Fatalf("disposition: %s", got)
	}
	checkPDF(t, response.Body.Bytes())
	if response := call("/sections/7/routine/pdf?term_id=1", "t2", "faculty"); response.Code != http.StatusForbidden {
		t.Fatalf("pdf for another teacher: %d", response.Code)
	}
	if response := call("/me/routines?term_id=1", "t1", "faculty"); response.Code != 200 || !strings.Contains(response.Body.String(), `"section_id":7`) {
		t.Fatalf("choices: %d %s", response.Code, response.Body)
	}
}
