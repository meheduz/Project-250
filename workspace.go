package main

import (
	"math"
	"net/http"
	"sort"
	"time"
)

type person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	BatchID   string `json:"batchId,omitempty"`
	StudentID string `json:"studentId,omitempty"`
}

type stats struct {
	Students int `json:"students"`
	Teachers int `json:"teachers"`
	Courses  int `json:"courses"`
	Batches  int `json:"batches"`
}

type workspace struct {
	User          User           `json:"user"`
	Department    Department     `json:"department"`
	Departments   []Department   `json:"departments"`
	Batches       []Batch        `json:"batches"`
	Users         []User         `json:"users"`
	People        []person       `json:"people"`
	Courses       []Course       `json:"courses"`
	Classes       []Class        `json:"classes"`
	Notices       []Notice       `json:"notices"`
	Marks         []Mark         `json:"marks"`
	Attendance    []Attendance   `json:"attendance"`
	Registrations []Registration `json:"registrations"`
	Messages      []Message      `json:"messages"`
	Stats         stats          `json:"stats"`
	CGPA          *float64       `json:"cgpa"`
	HighestCGPA   *float64       `json:"highestCgpa"`
	Today         string         `json:"today"`
	Weekday       string         `json:"weekday"`
}

func (a *app) workspace(w http.ResponseWriter, r *http.Request) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	d := &a.store.data
	user, err := a.authenticate(r, d)
	if err != nil {
		writeError(w, err)
		return
	}
	dep, err := departmentFor(d, user, r.URL.Query().Get("department"))
	if err != nil {
		writeError(w, err)
		return
	}
	now := time.Now().In(a.location)
	out := workspace{User: user, Today: now.Format("2006-01-02"), Weekday: now.Weekday().String()}
	for _, v := range d.Departments {
		if v.ID == dep {
			out.Department = v
		}
		if user.Role == admin || v.ID == dep {
			out.Departments = append(out.Departments, v)
		}
	}
	for _, b := range d.Batches {
		if b.DepartmentID == dep && (user.Role != student || b.ID == user.BatchID) {
			out.Batches = append(out.Batches, b)
		}
	}
	out.Stats.Batches = len(out.Batches)

	for _, u := range d.Users {
		if u.DepartmentID != dep {
			continue
		}
		switch u.Role {
		case student:
			out.Stats.Students++
		case teacher:
			out.Stats.Teachers++
		}
		if manages(user, dep) {
			out.Users = append(out.Users, u)
		}
		if user.Role != student || u.Role != student || u.ID == user.ID {
			out.People = append(out.People, person{u.ID, u.Name, u.Role, u.BatchID, u.StudentID})
		}
	}
	courseIDs := make(map[string]bool)
	for _, c := range d.Courses {
		if c.DepartmentID == dep && canReadCourse(user, c, d) {
			out.Courses = append(out.Courses, c)
			courseIDs[c.ID] = true
		}
	}
	out.Stats.Courses = len(out.Courses)
	for _, c := range d.Classes {
		if courseIDs[c.CourseID] {
			out.Classes = append(out.Classes, c)
		}
	}
	for _, n := range d.Notices {
		if n.DepartmentID == dep {
			out.Notices = append(out.Notices, n)
		}
	}
	sort.SliceStable(out.Notices, func(i, j int) bool { return out.Notices[i].Created > out.Notices[j].Created })
	for _, m := range d.Marks {
		if courseIDs[m.CourseID] && (user.Role != student || m.StudentID == user.ID) {
			out.Marks = append(out.Marks, m)
		}
	}
	for _, entry := range d.Attendance {
		if courseIDs[entry.CourseID] && (user.Role != student || entry.StudentID == user.ID) {
			out.Attendance = append(out.Attendance, entry)
		}
	}
	for _, r := range d.Registrations {
		if courseIDs[r.CourseID] && (user.Role != student || r.StudentID == user.ID) {
			out.Registrations = append(out.Registrations, r)
		}
	}
	if user.Role == student || user.Role == teacher {
		for i := len(d.Messages) - 1; i >= 0; i-- {
			m := d.Messages[i]
			if m.To == user.ID || m.From == user.ID {
				out.Messages = append(out.Messages, m)
			}
		}
	}
	if user.Role == student {
		out.CGPA, out.HighestCGPA = batchGPAs(d, user)
		out.Stats.Students = 0
		out.Stats.Teachers = 0
	}
	writeJSON(w, http.StatusOK, out)
}

func gradePoint(score float64) float64 {
	bounds := []float64{80, 75, 70, 65, 60, 55, 50, 45, 40}
	for i, bound := range bounds {
		if score >= bound {
			return 4 - float64(i)*.25
		}
	}
	return 0
}

func batchGPAs(d *Data, student User) (own, highest *float64) {
	courses := make(map[string]float64)
	for _, c := range d.Courses {
		if c.DepartmentID == student.DepartmentID && c.BatchID == student.BatchID {
			courses[c.ID] = c.Credits
		}
	}
	type total struct{ points, credits float64 }
	totals := make(map[string]total)
	for _, m := range d.Marks {
		credits := courses[m.CourseID]
		if credits == 0 {
			continue
		}
		agg := totals[m.StudentID]
		agg.points += gradePoint(m.Score) * credits
		agg.credits += credits
		totals[m.StudentID] = agg
	}
	for id, agg := range totals {
		value := math.Round(agg.points/agg.credits*100) / 100
		if id == student.ID {
			own = &value
		}
		if highest == nil || value > *highest {
			highest = &value
		}
	}
	return
}
