package main

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"
)

const workbookLimit = 5 << 20

var importHeaders = []string{"student_id", "course_code"}

func (a *app) importRegistrations(w http.ResponseWriter, r *http.Request, d *Data, user User) (any, error) {
	if user.Role != admin && user.Role != hod {
		return nil, forbidden()
	}
	r.Body = http.MaxBytesReader(w, r.Body, workbookLimit+65536)
	if err := r.ParseMultipartForm(workbookLimit + 65536); err != nil {
		return nil, bad("Upload an Excel workbook of 5 MB or less.")
	}
	defer r.MultipartForm.RemoveAll()
	department := r.FormValue("departmentId")
	if err := requireManaged(d, user, department); err != nil {
		return nil, err
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, bad("Choose an Excel workbook to import.")
	}
	defer file.Close()
	if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") || header.Size > workbookLimit {
		return nil, bad("Choose an .xlsx workbook of 5 MB or less.")
	}
	book, err := excelize.OpenReader(file, excelize.Options{UnzipSizeLimit: 32 << 20, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		return nil, bad("The Excel workbook could not be read.")
	}
	defer book.Close()
	sheets := book.GetSheetList()
	if len(sheets) == 0 {
		return nil, bad("The workbook needs a worksheet.")
	}
	rows, err := book.Rows(sheets[0])
	if err != nil {
		return nil, bad("The first worksheet could not be read.")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, bad("The first worksheet is empty.")
	}
	first, err := rows.Columns()
	if err != nil || len(first) < 2 || !strings.EqualFold(strings.TrimSpace(first[0]), importHeaders[0]) ||
		!strings.EqualFold(strings.TrimSpace(first[1]), importHeaders[1]) {
		return nil, bad("The first row must contain student_id and course_code in columns A and B.")
	}
	added, skipped, number := 0, 0, 1
	for rows.Next() {
		number++
		if number > 10001 {
			return nil, bad("Import up to 10,000 registrations at a time.")
		}
		cells, err := rows.Columns()
		if err != nil {
			return nil, rowError(number, "The row could not be read.")
		}
		if !slices.ContainsFunc(cells, func(value string) bool { return strings.TrimSpace(value) != "" }) {
			continue
		}
		if len(cells) < 2 || strings.TrimSpace(cells[0]) == "" || strings.TrimSpace(cells[1]) == "" {
			return nil, rowError(number, "Enter both a student ID and course code.")
		}
		var learner User
		for _, u := range d.Users {
			if u.Role == student && u.DepartmentID == department && strings.EqualFold(u.StudentID, strings.TrimSpace(cells[0])) {
				learner = u
				break
			}
		}
		if learner.ID == "" {
			return nil, rowError(number, "Student ID is outside this department or does not exist.")
		}
		var course Course
		for _, c := range d.Courses {
			if c.DepartmentID == department && c.BatchID == learner.BatchID && strings.EqualFold(c.Code, strings.TrimSpace(cells[1])) {
				course = c
				break
			}
		}
		if course.ID == "" {
			return nil, rowError(number, "Course code is outside the student's batch or does not exist.")
		}
		ok, err := register(d, course, learner)
		if err != nil {
			return nil, rowError(number, err.Error())
		}
		if ok {
			added++
		} else {
			skipped++
		}
	}
	if err := rows.Error(); err != nil {
		return nil, bad("A worksheet row could not be read.")
	}
	if added+skipped == 0 {
		return nil, bad("The workbook has no registration rows.")
	}
	return map[string]int{"added": added, "skipped": skipped}, nil
}

func (a *app) registrationTemplate(w http.ResponseWriter, r *http.Request) {
	a.store.mu.RLock()
	user, err := a.authenticate(r, &a.store.data)
	a.store.mu.RUnlock()
	if err != nil {
		writeError(w, err)
		return
	}
	if user.Role != admin && user.Role != hod {
		writeError(w, forbidden())
		return
	}
	book := excelize.NewFile()
	defer book.Close()
	sheet := book.GetSheetName(0)
	if err := errors.Join(
		book.SetSheetName(sheet, "Registrations"),
		book.SetSheetRow("Registrations", "A1", &importHeaders),
		book.SetColWidth("Registrations", "A", "B", 24),
	); err != nil {
		writeError(w, err)
		return
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="registration-template.xlsx"`)
	_, _ = w.Write(buffer.Bytes())
}
