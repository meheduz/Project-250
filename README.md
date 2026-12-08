# CampusDesk

CampusDesk is a local university management app. Go serves the API and the bundled web interface. Sign-in uses a signed, expiring JWT in an HttpOnly cookie. The app stores passwords as bcrypt hashes.

## Run locally

Install [Go 1.24 or newer](https://go.dev/dl/). Extract the source ZIP, open a terminal in the `university-management` folder, and run:

```sh
go run .
```

Open [http://localhost:3000](http://localhost:3000) and sign in with `admin@gmail.com` and `12345678`. Go downloads dependencies on the first build. The app requires Go alone and includes its frontend and image assets.

To build an executable:

```sh
go build -o campusdesk .
./campusdesk
```

On Windows, use `go build -o campusdesk.exe .` and run `.\campusdesk.exe`.

## Roles and access

| Role | Assigned by | Access |
| --- | --- | --- |
| Admin | Created at first startup | Switch between departments and manage users, batches, notices, courses, routines, attendance, marks, and course registrations. |
| Head of Department | Admin | Manage teachers, students, batches, notices, course assignments, routines, attendance, marks, and registrations in their department. |
| Teacher | HOD or Admin | View department results, record department attendance, enter marks for assigned courses, and exchange personal mail with students in the department. |
| Student | HOD or Admin | See registered courses and routines, personal attendance and marks, batch highest CGPA, department notices, and personal mail with teachers in the department. |

Everyone can edit their own name, email address, phone, bio, and password under **My profile**. Use **User directory** to create accounts and batches. Use **Courses & routine** to assign course teachers and add time slots. Personal mail stays inside CampusDesk.

CGPA is the credit-weighted mean of recorded course grade points on a 4.00 scale. The batch comparison uses the highest calculated CGPA in the same department and batch. Courses without recorded marks are excluded.

## Excel registration

Open **Course registration → Import Excel** and download the template. Keep `student_id` in column A and `course_code` in column B of the first sheet. Enter one student ID and course code per row, then upload the `.xlsx` file. The student and course must share a batch and belong to the selected department. Duplicate pairs are skipped. An invalid row cancels the full import and identifies the row to correct.

## Demo data

The default project includes sample data for Computer Science & Engineering, Business Administration, and English. Example accounts in Computer Science & Engineering all use `Campus123!`:

| Role | Email |
| --- | --- |
| HOD | `hod.cse@campus.test` |
| Teacher | `teacher1.cse@campus.test` |
| Student | `student1.cse@campus.test` |

## Configuration

Set environment variables before starting the app. Run one app process per data file.

| Variable | Default | Purpose |
| --- | --- | --- |
| `HOST` | `127.0.0.1` | Network address. |
| `PORT` | `3000` | HTTP port. |
| `DATA_FILE` | `data/campusdesk.json` | Local data file. The app creates it and saves changes atomically. |
| `SEED_DEMO` | `true` | Set to `false` before the first run for an admin account and starter departments and batches only. |
| `ADMIN_PASSWORD` | `12345678` | Initial admin password for a new data file. Existing users can change their own password from their profile. |
| `JWT_SECRET` | Random per startup | Set a secret of at least 32 bytes to preserve sessions across process restarts. |
