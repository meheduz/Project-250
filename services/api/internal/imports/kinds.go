package imports

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"campusflow/services/api/internal/httpx"
	"github.com/jackc/pgx/v5"
)

// Kind is one type of record that can be imported.
type Kind struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Columns     []Column `json:"columns"`
	// Roles may run this import.
	Roles []string `json:"-"`
	// apply saves one row and reports whether it created a record (true) or
	// updated an existing one (false).
	apply func(ctx context.Context, tx pgx.Tx, row Row) (bool, error)
}

// unusablePassword is stored for imported people. It is not a bcrypt hash,
// so no password matches it: they sign in with single sign-on, or after an
// administrator sets a password.
const unusablePassword = "!imported"

// Kinds lists the imports in the order a new university would run them.
var Kinds = []Kind{
	{
		Name: "schools", Label: "Schools and faculties", Roles: httpx.Admins,
		Description: "Top-level academic units. Matched by code.",
		Columns: []Column{
			{Name: "code", Required: true, Hint: "Short unique code, such as ENG"},
			{Name: "name", Required: true},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			return upsert(ctx, tx, `INSERT INTO schools (code, name) VALUES ($1, $2)
				ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name RETURNING (xmax = 0)`,
				row.Text("code"), row.Text("name"))
		},
	},
	{
		Name: "departments", Label: "Departments and institutes", Roles: httpx.Admins,
		Description: "Matched by code. Import schools first.",
		Columns: []Column{
			{Name: "code", Required: true},
			{Name: "name", Required: true},
			{Name: "school_code", Hint: "Code of the school it belongs to"},
			{Name: "kind", Hint: "department (default) or institute"},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			var school *int64
			if code := row.Text("school_code"); code != "" {
				id, err := lookup(ctx, tx, "SELECT id FROM schools WHERE code = $1", code, "school code")
				if err != nil {
					return false, err
				}
				school = &id
			}
			kind, err := oneOf(row, "kind", "department", "department", "institute")
			if err != nil {
				return false, err
			}
			return upsert(ctx, tx, `INSERT INTO departments (code, name, school_id, kind) VALUES ($1, $2, $3, $4)
				ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, school_id = EXCLUDED.school_id, kind = EXCLUDED.kind
				RETURNING (xmax = 0)`, row.Text("code"), row.Text("name"), school, kind)
		},
	},
	{
		Name: "programs", Label: "Programs", Roles: httpx.Admins,
		Description: "Degree programs. Matched by code. Import departments first.",
		Columns: []Column{
			{Name: "code", Required: true},
			{Name: "name", Required: true},
			{Name: "department_code", Required: true},
			{Name: "level", Hint: "undergraduate (default), masters, mphil or phd"},
			{Name: "semesters", Hint: "Number of semesters, 1-20 (default 8)"},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			department, err := lookup(ctx, tx, "SELECT id FROM departments WHERE code = $1", row.Text("department_code"), "department code")
			if err != nil {
				return false, err
			}
			level, err := oneOf(row, "level", "undergraduate", "undergraduate", "masters", "mphil", "phd")
			if err != nil {
				return false, err
			}
			semesters, err := row.Int("semesters", 8)
			if err != nil {
				return false, err
			}
			return upsert(ctx, tx, `INSERT INTO programs (code, name, department_id, level, semesters) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, department_id = EXCLUDED.department_id,
				level = EXCLUDED.level, semesters = EXCLUDED.semesters RETURNING (xmax = 0)`,
				row.Text("code"), row.Text("name"), department, level, semesters)
		},
	},
	{
		Name: "courses", Label: "Courses", Roles: httpx.Admins,
		Description: "The course catalogue. Matched by code.",
		Columns: []Column{
			{Name: "code", Required: true, Hint: "Such as CSE101"},
			{Name: "title", Required: true},
			{Name: "department_code", Required: true},
			{Name: "credits", Required: true, Hint: "Such as 3 or 1.5"},
			{Name: "requires_lab", Hint: "yes if it must be taught in a laboratory"},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			department, err := lookup(ctx, tx, "SELECT id FROM departments WHERE code = $1", row.Text("department_code"), "department code")
			if err != nil {
				return false, err
			}
			credits, err := strconv.ParseFloat(row.Text("credits"), 64)
			if err != nil || credits <= 0 || credits >= 100 {
				return false, fmt.Errorf("credits must be a positive number, got %q", row.Text("credits"))
			}
			lab, err := row.Bool("requires_lab")
			if err != nil {
				return false, err
			}
			return upsert(ctx, tx, `INSERT INTO courses (code, title, department_id, credits, requires_lab) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (code) DO UPDATE SET title = EXCLUDED.title, department_id = EXCLUDED.department_id,
				credits = EXCLUDED.credits, requires_lab = EXCLUDED.requires_lab RETURNING (xmax = 0)`,
				row.Text("code"), row.Text("title"), department, credits, lab)
		},
	},
	{
		Name: "sections", Label: "Student sections", Roles: httpx.Admins,
		Description: "Batches of students who take classes together. Matched by program, session and name.",
		Columns: []Column{
			{Name: "program_code", Required: true},
			{Name: "session", Hint: "Admission session, such as 2024-25"},
			{Name: "name", Required: true, Hint: "Such as A"},
			{Name: "semester", Required: true},
			{Name: "student_count", Required: true},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			program, err := lookup(ctx, tx, "SELECT id FROM programs WHERE code = $1", row.Text("program_code"), "program code")
			if err != nil {
				return false, err
			}
			semester, err := row.Int("semester", 0)
			if err != nil {
				return false, err
			}
			students, err := row.Int("student_count", 0)
			if err != nil {
				return false, err
			}
			return upsert(ctx, tx, `INSERT INTO student_sections (program_id, session, name, semester, student_count) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (program_id, session, name) DO UPDATE SET semester = EXCLUDED.semester, student_count = EXCLUDED.student_count
				RETURNING (xmax = 0)`, program, row.Text("session"), row.Text("name"), semester, students)
		},
	},
	{
		Name: "rooms", Label: "Rooms and laboratories", Roles: httpx.Managers,
		Description: "Teaching rooms the timetable can use. Matched by code.",
		Columns: []Column{
			{Name: "code", Required: true, Hint: "Such as A-101"},
			{Name: "name", Required: true},
			{Name: "capacity", Required: true},
			{Name: "is_laboratory", Hint: "yes for laboratories"},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			capacity, err := row.Int("capacity", 0)
			if err != nil {
				return false, err
			}
			lab, err := row.Bool("is_laboratory")
			if err != nil {
				return false, err
			}
			return upsert(ctx, tx, `INSERT INTO facilities (code, name, capacity, is_laboratory) VALUES ($1, $2, $3, $4)
				ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, capacity = EXCLUDED.capacity, is_laboratory = EXCLUDED.is_laboratory
				RETURNING (xmax = 0)`, row.Text("code"), row.Text("name"), capacity, lab)
		},
	},
	{
		Name: "people", Label: "Faculty and students", Roles: []string{"super_admin"},
		Description: "Accounts matched by email. New accounts have no password: people sign in with single sign-on, or after an administrator sets one.",
		Columns: []Column{
			{Name: "email", Required: true},
			{Name: "full_name", Required: true},
			{Name: "role", Required: true, Hint: "faculty or student"},
			{Name: "department_code", Hint: "For faculty"},
			{Name: "max_weekly_sessions", Hint: "Faculty teaching limit, 1-60"},
			{Name: "registration_no", Hint: "Required for students"},
			{Name: "program_code", Hint: "Required for students"},
			{Name: "session", Hint: "Student's section session, such as 2024-25"},
			{Name: "section", Hint: "Required for students: section name"},
		},
		apply: applyPerson,
	},
	{
		Name: "offerings", Label: "Course offerings", Roles: httpx.Schedulers,
		Description: "Which teacher teaches which course to which section in a term; the timetable is generated from these. Matched by term, course and section.",
		Columns: []Column{
			{Name: "term", Required: true, Hint: "Term name exactly as in CampusFlow"},
			{Name: "course_code", Required: true},
			{Name: "program_code", Required: true},
			{Name: "session", Hint: "Section session, such as 2024-25"},
			{Name: "section", Required: true},
			{Name: "faculty_email", Required: true},
			{Name: "weekly_sessions", Required: true, Hint: "1-7"},
		},
		apply: func(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
			term, err := lookup(ctx, tx, "SELECT id FROM academic_terms WHERE name = $1", row.Text("term"), "term")
			if err != nil {
				return false, err
			}
			course, err := lookup(ctx, tx, "SELECT id FROM courses WHERE code = $1", row.Text("course_code"), "course code")
			if err != nil {
				return false, err
			}
			section, err := findSection(ctx, tx, row)
			if err != nil {
				return false, err
			}
			var teacher string
			err = tx.QueryRow(ctx, `SELECT u.id::text FROM users u JOIN roles r ON r.id = u.role_id
				WHERE u.email = $1 AND u.is_active AND r.name IN ('faculty', 'hod', 'department_admin')`, row.Text("faculty_email")).Scan(&teacher)
			if errors.Is(err, pgx.ErrNoRows) {
				return false, fmt.Errorf("no active teacher has the email %q", row.Text("faculty_email"))
			}
			if err != nil {
				return false, err
			}
			sessions, err := row.Int("weekly_sessions", 0)
			if err != nil {
				return false, err
			}
			return upsert(ctx, tx, `INSERT INTO course_offerings (term_id, course_id, section_id, faculty_id, weekly_sessions) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (course_id, section_id, term_id) DO UPDATE SET faculty_id = EXCLUDED.faculty_id, weekly_sessions = EXCLUDED.weekly_sessions
				RETURNING (xmax = 0)`, term, course, section, teacher, sessions)
		},
	},
}

// Find returns the kind called name.
func Find(name string) (Kind, bool) {
	for _, kind := range Kinds {
		if kind.Name == name {
			return kind, true
		}
	}
	return Kind{}, false
}

func applyPerson(ctx context.Context, tx pgx.Tx, row Row) (bool, error) {
	role, err := oneOf(row, "role", "", "faculty", "student")
	if err != nil {
		return false, err
	}
	email := strings.ToLower(row.Text("email"))
	if !strings.Contains(email, "@") || strings.ContainsAny(email, " ,;") {
		return false, fmt.Errorf("email %q is not a valid address", row.Text("email"))
	}
	var department *int64
	if code := row.Text("department_code"); code != "" {
		id, err := lookup(ctx, tx, "SELECT id FROM departments WHERE code = $1", code, "department code")
		if err != nil {
			return false, err
		}
		department = &id
	}
	// An existing account keeps its role: imports never change what someone
	// may do, so a spreadsheet cannot turn a student into an administrator.
	var existingRole string
	err = tx.QueryRow(ctx, `SELECT r.name FROM users u JOIN roles r ON r.id = u.role_id WHERE u.email = $1`, email).Scan(&existingRole)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if existingRole != "" && existingRole != role {
		return false, fmt.Errorf("%s already has an account with the role %s; change roles on the Users page", email, existingRole)
	}
	var user string
	var created bool
	err = tx.QueryRow(ctx, `INSERT INTO users (role_id, department_id, email, full_name, password_hash)
		VALUES ((SELECT id FROM roles WHERE name = $1), $2, $3, $4, $5)
		ON CONFLICT (email) DO UPDATE SET full_name = EXCLUDED.full_name,
			department_id = COALESCE(EXCLUDED.department_id, users.department_id), updated_at = now()
		RETURNING id::text, (xmax = 0)`, role, department, email, row.Text("full_name"), unusablePassword).Scan(&user, &created)
	if err != nil {
		return false, err
	}
	switch role {
	case "student":
		for _, name := range []string{"registration_no", "program_code", "section"} {
			if row.Text(name) == "" {
				return false, fmt.Errorf("%s is required for students", name)
			}
		}
		section, err := findSection(ctx, tx, row)
		if err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO student_profiles (user_id, registration_no, section_id) VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE SET registration_no = EXCLUDED.registration_no, section_id = EXCLUDED.section_id`,
			user, row.Text("registration_no"), section); err != nil {
			return false, err
		}
	case "faculty":
		if row.Text("max_weekly_sessions") != "" {
			limit, err := row.Int("max_weekly_sessions", 0)
			if err != nil {
				return false, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO faculty_profiles (user_id, max_weekly_sessions) VALUES ($1, $2)
				ON CONFLICT (user_id) DO UPDATE SET max_weekly_sessions = EXCLUDED.max_weekly_sessions`, user, limit); err != nil {
				return false, err
			}
		}
	}
	return created, nil
}

func findSection(ctx context.Context, tx pgx.Tx, row Row) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `SELECT s.id FROM student_sections s JOIN programs p ON p.id = s.program_id
		WHERE p.code = $1 AND s.session = $2 AND s.name = $3`, row.Text("program_code"), row.Text("session"), row.Text("section")).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		where := row.Text("program_code") + " section " + row.Text("section")
		if row.Text("session") != "" {
			where += " (session " + row.Text("session") + ")"
		}
		return 0, fmt.Errorf("no section %s; import sections first", where)
	}
	return id, err
}

func lookup(ctx context.Context, tx pgx.Tx, query, value, what string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, query, value).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("unknown %s %q", what, value)
	}
	return id, err
}

func upsert(ctx context.Context, tx pgx.Tx, query string, args ...any) (bool, error) {
	var created bool
	err := tx.QueryRow(ctx, query, args...).Scan(&created)
	return created, err
}

// oneOf reads a column that must be one of allowed, or fallback when empty.
func oneOf(row Row, name, fallback string, allowed ...string) (string, error) {
	value := strings.ToLower(row.Text(name))
	if value == "" {
		if fallback == "" {
			return "", fmt.Errorf("%s is required", name)
		}
		return fallback, nil
	}
	for _, option := range allowed {
		if value == option {
			return value, nil
		}
	}
	return "", fmt.Errorf("%s must be one of %s, got %q", name, strings.Join(allowed, ", "), row.Text(name))
}
