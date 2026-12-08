package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	admin   = "admin"
	hod     = "hod"
	teacher = "teacher"
	student = "student"
)

type Department struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Batch struct {
	ID           string `json:"id"`
	DepartmentID string `json:"departmentId"`
	Name         string `json:"name"`
	Year         string `json:"year"`
}

type User struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	DepartmentID string `json:"departmentId"`
	BatchID      string `json:"batchId"`
	StudentID    string `json:"studentId"`
	Phone        string `json:"phone"`
	Bio          string `json:"bio"`
	Version      int    `json:"-"`
}

type Course struct {
	ID           string  `json:"id"`
	DepartmentID string  `json:"departmentId"`
	BatchID      string  `json:"batchId"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	TeacherID    string  `json:"teacherId"`
	Credits      float64 `json:"credits"`
	Semester     string  `json:"semester"`
}

type Class struct {
	ID       string `json:"id"`
	CourseID string `json:"courseId"`
	Day      string `json:"day"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Room     string `json:"room"`
}

type Notice struct {
	ID           string `json:"id"`
	DepartmentID string `json:"departmentId"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	Category     string `json:"category"`
	Author       string `json:"author"`
	Created      string `json:"created"`
}

type Mark struct {
	CourseID  string  `json:"courseId"`
	StudentID string  `json:"studentId"`
	Score     float64 `json:"score"`
}

type Attendance struct {
	CourseID  string `json:"courseId"`
	StudentID string `json:"studentId"`
	Date      string `json:"date"`
	Status    string `json:"status"`
}

type Registration struct {
	CourseID  string `json:"courseId"`
	StudentID string `json:"studentId"`
}

type Message struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Created string `json:"created"`
	Read    bool   `json:"read"`
}

type Data struct {
	Departments   []Department
	Batches       []Batch
	Users         []User
	Hashes        map[string]string
	Versions      map[string]int
	Courses       []Course
	Classes       []Class
	Notices       []Notice
	Marks         []Mark
	Attendance    []Attendance
	Registrations []Registration
	Messages      []Message
}

func (d *Data) user(id string) User {
	for _, u := range d.Users {
		if u.ID == id {
			u.Version = d.Versions[id]
			return u
		}
	}
	return User{}
}

func (d *Data) course(id string) Course {
	for _, c := range d.Courses {
		if c.ID == id {
			return c
		}
	}
	return Course{}
}

func (d *Data) registered(course, user string) bool {
	for _, entry := range d.Registrations {
		if entry.CourseID == course && entry.StudentID == user {
			return true
		}
	}
	return false
}

type Store struct {
	mu   sync.RWMutex
	path string
	data Data
}

func openStore(path, password string, demo bool, now time.Time) (*Store, error) {
	s := &Store{path: path}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("read data: %w", err)
		}
		return s, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	d, err := initialData(password, demo, now)
	if err != nil {
		return nil, err
	}
	if err := s.save(d); err != nil {
		return nil, err
	}
	s.data = d
	return s, nil
}

func (s *Store) save(d Data) error {
	f, err := os.CreateTemp(filepath.Dir(s.path), ".campusdesk-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(d); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path)
}

// apply commits the entire change or preserves the previous data on failure.
func (s *Store) apply(update func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	var next Data
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	if err := update(&next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func initialData(password string, demo bool, now time.Time) (Data, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Data{}, err
	}
	d := Data{
		Departments: []Department{{ID: "cse", Name: "Computer Science and Engineering"}},
		Users:       []User{{ID: "admin", Name: "Admin", Email: "admin@gmail.com", Role: admin}},
		Hashes:      map[string]string{"admin": string(hash)}, Versions: map[string]int{},
		Batches: []Batch{
			{ID: "cse-2024", DepartmentID: "cse", Name: "Batch 2024", Year: "Year 1"},
		},
	}
	if !demo {
		return d, nil
	}
	demoHash, err := bcrypt.GenerateFromPassword([]byte("Campus123!"), bcrypt.DefaultCost)
	if err != nil {
		return Data{}, err
	}
	add := func(u User) {
		d.Users = append(d.Users, u)
		d.Hashes[u.ID] = string(demoHash)
	}
	add(User{ID: "cse-hod", Name: "Dr. Farhana Rahman", Email: "hod.cse@campus.test", Role: hod, DepartmentID: "cse"})
	for _, t := range []struct{ id, name, email string }{
		{"cse-t1", "Dr. Farid Ahmed", "ahmed.cse@campus.test"},
		{"cse-t2", "Dr. Nusrat Hasan", "hasan.cse@campus.test"},
		{"cse-t3", "Tanvir Rahman", "rahman.cse@campus.test"},
	} {
		add(User{ID: t.id, Name: t.name, Email: t.email, Role: teacher, DepartmentID: "cse"})
	}
	for i, name := range []string{
		"Ayaan Ahmed", "Sumaiya Islam", "Mahir Hossain", "Nadia Sultana", "Arif Rahman",
		"Anika Kabir", "Rafi Hasan", "Sadia Chowdhury", "Imran Ahmed", "Zarin Islam",
	} {
		id := fmt.Sprintf("cse-s%d", i+1)
		add(User{ID: id, Name: name, Email: fmt.Sprintf("student%d.cse@campus.test", i+1),
			Role: student, DepartmentID: "cse", BatchID: "cse-2024",
			StudentID: fmt.Sprintf("2024331%03d", i+1)})
	}
	d.Courses = []Course{
		{ID: "cse-c1", DepartmentID: "cse", BatchID: "cse-2024", Code: "CSE 1101", Name: "Introduction to Programming", TeacherID: "cse-t1", Credits: 3, Semester: "1-1"},
		{ID: "cse-c2", DepartmentID: "cse", BatchID: "cse-2024", Code: "CSE 1102", Name: "Discrete Mathematics", TeacherID: "cse-t2", Credits: 3, Semester: "1-1"},
		{ID: "cse-c3", DepartmentID: "cse", BatchID: "cse-2024", Code: "CSE 1201", Name: "Data Structures", TeacherID: "cse-t3", Credits: 3, Semester: "1-2"},
	}
	d.Classes = []Class{
		{ID: "cls-1a", CourseID: "cse-c1", Day: "Sunday", Start: "09:00", End: "10:30", Room: "Room 301"},
		{ID: "cls-1b", CourseID: "cse-c1", Day: "Tuesday", Start: "09:00", End: "10:30", Room: "Room 301"},
		{ID: "cls-2a", CourseID: "cse-c2", Day: "Monday", Start: "11:00", End: "12:30", Room: "Room 205"},
		{ID: "cls-2b", CourseID: "cse-c2", Day: "Wednesday", Start: "11:00", End: "12:30", Room: "Room 205"},
		{ID: "cls-3a", CourseID: "cse-c3", Day: "Sunday", Start: "11:00", End: "12:30", Room: "Lab 2"},
		{ID: "cls-3b", CourseID: "cse-c3", Day: "Thursday", Start: "14:00", End: "15:30", Room: "Lab 2"},
	}
	for i := 1; i <= 10; i++ {
		sid := fmt.Sprintf("cse-s%d", i)
		for _, c := range d.Courses {
			d.Registrations = append(d.Registrations, Registration{CourseID: c.ID, StudentID: sid})
		}
	}
	// Previous semester (1-1): attendance for CSE 1101 over 8 dates
	for i := 1; i <= 10; i++ {
		sid := fmt.Sprintf("cse-s%d", i)
		for j := 0; j < 8; j++ {
			date := now.AddDate(0, 0, -(90 - j*8)).Format("2006-01-02")
			status := "Present"
			if (i+j)%7 == 0 {
				status = "Absent"
			}
			d.Attendance = append(d.Attendance, Attendance{CourseID: "cse-c1", StudentID: sid, Date: date, Status: status})
		}
		// Current semester (1-2): attendance for CSE 1201 over 4 recent dates
		for _, date := range []string{
			now.AddDate(0, 0, -15).Format("2006-01-02"),
			now.AddDate(0, 0, -10).Format("2006-01-02"),
			now.AddDate(0, 0, -5).Format("2006-01-02"),
			now.Format("2006-01-02"),
		} {
			status := "Present"
			if i == 3 || i == 7 {
				status = "Absent"
			}
			d.Attendance = append(d.Attendance, Attendance{CourseID: "cse-c3", StudentID: sid, Date: date, Status: status})
		}
	}
	// Results for completed semester 1-1 courses
	for i, scores := range [][]float64{
		{85, 72, 90, 68, 78, 82, 65, 88, 75, 70},
		{80, 68, 86, 72, 76, 84, 60, 90, 73, 67},
	} {
		courseID := fmt.Sprintf("cse-c%d", i+1)
		for j, score := range scores {
			d.Marks = append(d.Marks, Mark{CourseID: courseID, StudentID: fmt.Sprintf("cse-s%d", j+1), Score: score})
		}
	}
	d.Notices = []Notice{
		{ID: "cse-notice-1", DepartmentID: "cse", Title: "Result published: Semester 1-1", Body: "Results for Semester 1-1 (Introduction to Programming and Discrete Mathematics) have been published. Students can view their results on the Exam results page.", Category: "Exams", Author: "Dr. Farhana Rahman", Created: now.AddDate(0, 0, -20).Format(time.RFC3339)},
		{ID: "cse-notice-2", DepartmentID: "cse", Title: "Class routine updated for Semester 1-2", Body: "The class routine for the current semester (1-2) has been updated. Please check the Courses & routine page for the updated schedule.", Category: "Academic", Author: "Dr. Farhana Rahman", Created: now.AddDate(0, 0, -5).Format(time.RFC3339)},
		{ID: "cse-notice-3", DepartmentID: "cse", Title: "Course registration for Semester 1-2 open", Body: "Course registration for the current semester is now open. Students must complete their registrations before the deadline.", Category: "Registration", Author: "Dr. Farhana Rahman", Created: now.AddDate(0, 0, -25).Format(time.RFC3339)},
	}
	d.Messages = []Message{{ID: "cse-msg-1", From: "cse-t1", To: "cse-s1",
		Subject: "Welcome to CSE 1101", Body: "Welcome to Introduction to Programming. Course materials will be shared through the notice board. Feel free to reach out if you have questions.",
		Created: now.AddDate(0, 0, -30).Format(time.RFC3339)}}
	return d, nil
}
