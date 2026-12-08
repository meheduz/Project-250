package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (a *app) profile(w http.ResponseWriter, r *http.Request) {
	var update User
	err := a.store.apply(func(d *Data) error {
		user, err := a.authenticate(r, d)
		if err != nil {
			return err
		}
		var input struct{ Name, Email, Phone, Bio, CurrentPassword, NewPassword string }
		if err := decode(w, r, &input); err != nil {
			return err
		}
		if !validLength(input.Name, 120) || len(input.Phone) > 40 || len(input.Bio) > 1000 {
			return bad("Check your name, phone number, and bio.")
		}
		email, err := normalizedEmail(input.Email)
		if err != nil {
			return err
		}
		if emailUsed(d, email, user.ID) {
			return bad("This email is already used by another account.")
		}
		if input.NewPassword != "" {
			if err := validPassword(input.NewPassword); err != nil {
				return err
			}
			if bcrypt.CompareHashAndPassword([]byte(d.Hashes[user.ID]), []byte(input.CurrentPassword)) != nil {
				return bad("The current password is incorrect.")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			d.Hashes[user.ID] = string(hash)
			if d.Versions == nil {
				d.Versions = make(map[string]int)
			}
			user.Version++
			d.Versions[user.ID] = user.Version
		}
		user.Name, user.Email = strings.TrimSpace(input.Name), email
		user.Phone, user.Bio = strings.TrimSpace(input.Phone), strings.TrimSpace(input.Bio)
		i := slices.IndexFunc(d.Users, func(u User) bool { return u.ID == user.ID })
		d.Users[i] = user
		update = user
		return nil
	})
	if err != nil {
		writeError(w, err)
		return
	}
	if err := a.setSession(w, r, update); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, update)
}

func (a *app) createUser(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var input struct{ Name, Email, Password, Role, DepartmentID, BatchID, StudentID string }
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	if err := requireManaged(d, user, input.DepartmentID); err != nil {
		return nil, err
	}
	switch input.Role {
	case hod:
		if user.Role != admin {
			return nil, forbidden()
		}
	case student, teacher:
	default:
		return nil, forbidden()
	}
	if !validLength(input.Name, 120) {
		return nil, missingField("name")
	}
	email, err := normalizedEmail(input.Email)
	if err != nil {
		return nil, err
	}
	if emailUsed(d, email, "") {
		return nil, bad("An account already uses this email.")
	}
	if err := validPassword(input.Password); err != nil {
		return nil, err
	}
	created := User{ID: newID(), Name: strings.TrimSpace(input.Name), Email: email, Role: input.Role, DepartmentID: input.DepartmentID}
	if input.Role == student {
		if !batchIn(d, input.BatchID, input.DepartmentID) {
			return nil, bad("Select a batch in this department.")
		}
		studentID := strings.TrimSpace(input.StudentID)
		if !validLength(studentID, 40) {
			return nil, missingField("student ID")
		}
		for _, u := range d.Users {
			if u.DepartmentID == input.DepartmentID && strings.EqualFold(u.StudentID, studentID) {
				return nil, bad("This student ID is already used in the department.")
			}
		}
		created.BatchID, created.StudentID = input.BatchID, studentID
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	d.Users = append(d.Users, created)
	d.Hashes[created.ID] = string(hash)
	return created, nil
}

func (a *app) deleteUser(_ http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	id := r.PathValue("id")
	i := slices.IndexFunc(d.Users, func(u User) bool { return u.ID == id })
	if i < 0 {
		return nil, notFound()
	}
	target := d.Users[i]
	if target.Role != student && target.Role != teacher {
		return nil, bad("Only student and teacher accounts can be deleted.")
	}
	if !manages(user, target.DepartmentID) {
		return nil, forbidden()
	}
	d.Users = slices.Delete(d.Users, i, i+1)
	delete(d.Hashes, id)
	d.Registrations = slices.DeleteFunc(d.Registrations, func(r Registration) bool { return r.StudentID == id })
	d.Attendance = slices.DeleteFunc(d.Attendance, func(a Attendance) bool { return a.StudentID == id })
	d.Marks = slices.DeleteFunc(d.Marks, func(m Mark) bool { return m.StudentID == id })
	d.Messages = slices.DeleteFunc(d.Messages, func(m Message) bool { return m.From == id || m.To == id })
	if target.Role == teacher {
		for j := range d.Courses {
			if d.Courses[j].TeacherID == id {
				d.Courses[j].TeacherID = ""
			}
		}
	}
	return nil, nil
}

func (a *app) createDepartment(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	if user.Role != admin {
		return nil, forbidden()
	}
	var input struct{ Code, Name string }
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	id := strings.ToLower(strings.TrimSpace(input.Code))
	if !validLength(id, 12) || strings.Trim(id, "abcdefghijklmnopqrstuvwxyz0123456789") != "" {
		return nil, bad("Use a department code with up to 12 letters or digits.")
	}
	if !validLength(input.Name, 100) {
		return nil, missingField("department name")
	}
	if departmentExists(d, id) {
		return nil, bad("This department code is already in use.")
	}
	dep := Department{ID: id, Name: strings.TrimSpace(input.Name)}
	d.Departments = append(d.Departments, dep)
	return dep, nil
}

func (a *app) createBatch(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var input struct{ DepartmentID, Name, Year string }
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	if err := requireManaged(d, user, input.DepartmentID); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(input.Name)
	if !validLength(name, 60) || !validLength(input.Year, 40) {
		return nil, bad("Enter a batch name and year or cohort label.")
	}
	if slices.ContainsFunc(d.Batches, func(b Batch) bool {
		return b.DepartmentID == input.DepartmentID && strings.EqualFold(b.Name, name)
	}) {
		return nil, bad("This batch already exists in the department.")
	}
	batch := Batch{ID: newID(), DepartmentID: input.DepartmentID, Name: name, Year: strings.TrimSpace(input.Year)}
	d.Batches = append(d.Batches, batch)
	return batch, nil
}

func (a *app) saveCourse(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var c Course
	if err := decode(w, r, &c); err != nil {
		return nil, err
	}
	if err := requireManaged(d, user, c.DepartmentID); err != nil {
		return nil, err
	}
	c.Code, c.Name = strings.ToUpper(strings.TrimSpace(c.Code)), strings.TrimSpace(c.Name)
	if !validLength(c.Code, 25) || !validLength(c.Name, 120) || c.Credits <= 0 || c.Credits > 30 {
		return nil, bad("Enter a course code, name, and credits between 0 and 30.")
	}
	if !batchIn(d, c.BatchID, c.DepartmentID) {
		return nil, bad("Select a batch in this department.")
	}
	if c.TeacherID != "" {
		t := d.user(c.TeacherID)
		if t.Role != teacher || t.DepartmentID != c.DepartmentID {
			return nil, bad("Select a teacher in this department.")
		}
	}
	if slices.ContainsFunc(d.Courses, func(other Course) bool {
		return other.ID != c.ID && other.BatchID == c.BatchID && strings.EqualFold(other.Code, c.Code)
	}) {
		return nil, bad("This course code is already used in the selected batch.")
	}
	if c.ID == "" {
		c.ID = newID()
		d.Courses = append(d.Courses, c)
		return c, nil
	}
	current := d.course(c.ID)
	if current.ID == "" || current.DepartmentID != c.DepartmentID {
		return nil, notFound()
	}
	if current.BatchID != c.BatchID && slices.ContainsFunc(d.Registrations, func(r Registration) bool { return r.CourseID == c.ID }) {
		return nil, bad("A course with registrations must stay in its current batch.")
	}
	i := slices.IndexFunc(d.Courses, func(existing Course) bool { return existing.ID == c.ID })
	d.Courses[i] = c
	return c, nil
}

var weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

func (a *app) saveClass(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var c Class
	if err := decode(w, r, &c); err != nil {
		return nil, err
	}
	course := d.course(c.CourseID)
	if course.ID == "" {
		return nil, notFound()
	}
	if !manages(user, course.DepartmentID) {
		return nil, forbidden()
	}
	start, startErr := time.Parse("15:04", c.Start)
	end, endErr := time.Parse("15:04", c.End)
	if !slices.Contains(weekdays, c.Day) || startErr != nil || endErr != nil || !start.Before(end) || !validLength(c.Room, 60) {
		return nil, bad("Select a weekday, room, and valid start and end times.")
	}
	c.Start, c.End, c.Room = start.Format("15:04"), end.Format("15:04"), strings.TrimSpace(c.Room)
	if c.ID == "" {
		c.ID = newID()
		d.Classes = append(d.Classes, c)
		return c, nil
	}
	i := slices.IndexFunc(d.Classes, func(existing Class) bool { return existing.ID == c.ID && existing.CourseID == c.CourseID })
	if i < 0 {
		return nil, notFound()
	}
	d.Classes[i] = c
	return c, nil
}

func (a *app) deleteClass(_ http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	i := slices.IndexFunc(d.Classes, func(c Class) bool { return c.ID == r.PathValue("id") })
	if i < 0 {
		return nil, notFound()
	}
	if !manages(user, d.course(d.Classes[i].CourseID).DepartmentID) {
		return nil, forbidden()
	}
	d.Classes = slices.Delete(d.Classes, i, i+1)
	return nil, nil
}

func (a *app) saveNotice(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var n Notice
	if err := decode(w, r, &n); err != nil {
		return nil, err
	}
	if err := requireManaged(d, user, n.DepartmentID); err != nil {
		return nil, err
	}
	if !validLength(n.Title, 140) || !validLength(n.Body, 5000) ||
		!slices.Contains([]string{"Academic", "Exams", "Registration", "Attendance", "General"}, n.Category) {
		return nil, bad("Enter a title, category, and notice text.")
	}
	n.Title, n.Body = strings.TrimSpace(n.Title), strings.TrimSpace(n.Body)
	if n.ID == "" {
		n.ID, n.Author, n.Created = newID(), user.Name, nowStamp(a)
		d.Notices = append(d.Notices, n)
		return n, nil
	}
	i := slices.IndexFunc(d.Notices, func(other Notice) bool { return other.ID == n.ID && other.DepartmentID == n.DepartmentID })
	if i < 0 {
		return nil, notFound()
	}
	n.Author, n.Created = d.Notices[i].Author, d.Notices[i].Created
	d.Notices[i] = n
	return n, nil
}

func (a *app) saveAttendance(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var input struct {
		CourseID, Date string
		Records        []Attendance
	}
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	c := d.course(input.CourseID)
	if !attendanceWrite(user, c) {
		return nil, forbidden()
	}
	date, err := time.ParseInLocation("2006-01-02", input.Date, a.location)
	if err != nil || date.After(time.Now().In(a.location)) || len(input.Records) == 0 {
		return nil, bad("Select a valid date and record at least one attendance status.")
	}
	for _, record := range input.Records {
		if !d.registered(c.ID, record.StudentID) || !slices.Contains([]string{"Present", "Absent", "Late", "Excused"}, record.Status) {
			return nil, bad("Each record must have a registered student and a valid status.")
		}
		i := slices.IndexFunc(d.Attendance, func(entry Attendance) bool {
			return entry.CourseID == c.ID && entry.StudentID == record.StudentID && entry.Date == input.Date
		})
		record.CourseID, record.Date = c.ID, input.Date
		if i >= 0 {
			d.Attendance[i] = record
		} else {
			d.Attendance = append(d.Attendance, record)
		}
	}
	return nil, nil
}

func (a *app) saveResults(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var input struct {
		CourseID string
		Records  []struct {
			StudentID string
			Score     *float64
		}
	}
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	c := d.course(input.CourseID)
	if !canWriteCourse(user, c) {
		return nil, forbidden()
	}
	if len(input.Records) == 0 {
		return nil, bad("Enter at least one mark.")
	}
	for _, record := range input.Records {
		if !d.registered(c.ID, record.StudentID) || (record.Score != nil && (*record.Score < 0 || *record.Score > 100)) {
			return nil, bad("Use registered students and marks between 0 and 100.")
		}
		i := slices.IndexFunc(d.Marks, func(entry Mark) bool { return entry.CourseID == c.ID && entry.StudentID == record.StudentID })
		if record.Score == nil {
			if i >= 0 {
				d.Marks = slices.Delete(d.Marks, i, i+1)
			}
			continue
		}
		entry := Mark{CourseID: c.ID, StudentID: record.StudentID, Score: *record.Score}
		if i >= 0 {
			d.Marks[i] = entry
		} else {
			d.Marks = append(d.Marks, entry)
		}
	}
	return nil, nil
}

func canSend(from, to User) bool {
	return from.DepartmentID != "" && from.DepartmentID == to.DepartmentID &&
		((from.Role == student && to.Role == teacher) || (from.Role == teacher && to.Role == student))
}

func (a *app) sendMail(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var input struct{ To, Subject, Body string }
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	if !canSend(user, d.user(input.To)) {
		return nil, forbidden()
	}
	if !validLength(input.Subject, 160) || !validLength(input.Body, 5000) {
		return nil, bad("Enter a subject and message.")
	}
	message := Message{ID: newID(), From: user.ID, To: input.To, Subject: strings.TrimSpace(input.Subject),
		Body: strings.TrimSpace(input.Body), Created: nowStamp(a)}
	d.Messages = append(d.Messages, message)
	return message, nil
}

func (a *app) readMail(_ http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	for i, message := range d.Messages {
		if message.ID == r.PathValue("id") && message.To == user.ID {
			d.Messages[i].Read = true
			return nil, nil
		}
	}
	return nil, notFound()
}

func (a *app) saveRegistration(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	var input Registration
	if err := decode(w, r, &input); err != nil {
		return nil, err
	}
	c := d.course(input.CourseID)
	if !manages(user, c.DepartmentID) {
		return nil, forbidden()
	}
	added, err := register(d, c, d.user(input.StudentID))
	return map[string]bool{"added": added}, err
}

func register(d *Data, c Course, u User) (bool, error) {
	if c.ID == "" || u.Role != student || u.DepartmentID != c.DepartmentID || u.BatchID != c.BatchID {
		return false, bad("The student and course must belong to the same department and batch.")
	}
	if d.registered(c.ID, u.ID) {
		return false, nil
	}
	d.Registrations = append(d.Registrations, Registration{CourseID: c.ID, StudentID: u.ID})
	return true, nil
}

func rowError(row int, message string) error {
	return bad(fmt.Sprintf("Row %d: %s", row, message))
}
