# CampusFlow project report

CampusFlow is a university operations system for SUST: academic structure, timetable generation, rooms and reservations, exams, equipment, maintenance, notifications, analytics and audit. This report maps requirements to the code, explains the main design decisions, and records how the scheduler and the rest of the system were tested.

## 1. Requirements traceability

| # | Requirement | Where it is implemented | How it is verified |
|---|---|---|---|
| R1 | Roles and login (JWT, OIDC SSO, role-based access) | `services/api/internal/auth`, `users` | `auth` tests, e2e login |
| R2 | Departments, programs, courses, sections, terms, offerings | `internal/academic`, migrations 002–006 | `modules_test.go` |
| R3 | Teacher availability and workload limits (hard) | `internal/faculty`, solver availability check | `modules_test.go`, `planted_test.go` |
| R4 | Teacher preferences (soft, weighted) | migration 017, `faculty/handler.go`, `schedules/term.go`, solver penalty | `TestPreferences…`, `preferences.test.ts` |
| R5 | Automatic timetable with no clashes | `services/scheduler/solver` | 30 planted instances, infeasibility proof test |
| R6 | Soft quality: gaps, long runs, room fit | `teachingDayPenalty`, room penalty, `improve` | `TestTeachingDayPenalty` |
| R7 | Manual adjustment of a draft | `PUT /timetables/{id}/sessions/{index}`, `solver/move.go`, timetable page move panel | `move_test.go`, `TestDraftEditingAndHODApproval`, e2e |
| R8 | Review: HOD/admin approves, not their own draft | `schedules/timetables.go` (`ApproverRoles`) | `TestDraftEditingAndHODApproval` |
| R9 | Publish without clashing reservations | `checkBookings` in `Publish` | `modules_test.go` publish-blocked test |
| R10 | Rooms, reservations, approval | `internal/facilities`, migration 015 | `modules_test.go` |
| R11 | Exams and room allocation, never over a published class | `internal/exams` (`ClassClash`) | exams-blocked test |
| R12 | Equipment custody, maintenance workflow | `internal/inventory`, `internal/maintenance` | `modules_test.go` |
| R13 | Notifications and announcements | `internal/notifications` | `modules_test.go` |
| R14 | Analytics and room reports | `internal/analytics` | report test |
| R15 | Audit log of every change | `internal/audit` middleware | audit tests |
| R16 | Accessibility | `docs/accessibility.md` | 48 Playwright axe checks |
| R17 | Secure hosting | Supabase (RLS, migration 018), Render, Vercel; `docs/deploy-cloud.md` | RLS checked on scratch DB and live (29/29 tables) |

## 2. Architecture

```mermaid
flowchart LR
  B[Browser] --> W[Next.js on Vercel]
  W -- proxy secret + JWT --> A[Go API on Render]
  A --> D[(PostgreSQL on Supabase)]
  A -- job queue table --> S[Scheduler worker]
  S --> D
```

The API is a modular monolith; the worker runs in the same Render service but only talks to the API through the `schedule_jobs` table. See `architecture.md` for module boundaries.

### Core data model

```mermaid
erDiagram
  DEPARTMENT ||--o{ PROGRAM : has
  PROGRAM ||--o{ SECTION : has
  COURSE ||--o{ OFFERING : "offered as"
  SECTION ||--o{ OFFERING : takes
  TERM ||--o{ OFFERING : in
  USER ||--o{ OFFERING : teaches
  USER ||--o{ AVAILABILITY : has
  USER ||--o| FACULTY_PREFERENCE : has
  TERM ||--o{ TIMETABLE : has
  TIMETABLE ||--o{ SESSION : contains
  FACILITY ||--o{ SESSION : hosts
  FACILITY ||--o{ RESERVATION : booked
  FACILITY ||--o{ EXAM : hosts
```

### Timetable lifecycle

```mermaid
sequenceDiagram
  actor Admin
  participant API
  participant Worker
  actor HOD
  Admin->>API: POST /terms/{id}/generate
  API->>Worker: queue job (request incl. preferences)
  Worker->>Worker: CSP search, then local improvement
  Worker->>API: draft timetable (or infeasible / gave up)
  Admin->>API: PUT /timetables/{id}/sessions/{i} (optional moves)
  HOD->>API: POST /timetables/{id}/approve
  Admin->>API: POST /timetables/{id}/publish
  API-->>API: refuse if a reservation overlaps
  API->>Admin: notifications to teachers and students
```

## 3. Design decisions and deviations

- **CSP search instead of greedy placement.** The first solver used a fixed order and a 100k step cap, which reported "no solution" for about 1 in 5 solvable inputs. It was replaced by backtracking with dynamic MRV, forward checking (with an undo trail), symmetry breaking and restarts. Three distinct outcomes are reported so users are never told a solvable term is impossible.
- **Preferences are soft.** Teachers can only shift the score; a preference never removes a feasible timetable.
- **Supabase as Postgres only.** The app keeps its own JWT/OIDC auth, so Supabase Auth and its client keys are not used; RLS denies all access except the two app roles.
- **Worker inside the API service.** Free hosting tiers allowed one web service; the worker still uses only the job table, so it can be split out again without code changes.
- **SUST terms.** Terms are named by session and year/semester (for example "1st Year 1st Semester (Session 2025-26)"), not Spring/Summer.

## 4. Solver evaluation

Planted-solution benchmark (`go test ./solver -run Planted -v`): each instance is built around a hidden valid timetable, so it is known to be solvable.

| Measure | Old solver | New solver |
|---|---|---|
| Planted instances solved | ≈80% | 30 / 30 |
| Worst time, planted instances | n/a (gave up) | 1.7 s |
| 20 sections, 600 slot-room pairs | timed out | ≈7.6 s incl. 10 s improve cap |
| Infeasible input detected as infeasible | no (gave up) | yes, `TestProvesInfeasibility` |

## 5. Testing

| Layer | Tool | Result |
|---|---|---|
| Scheduler unit and benchmark tests | `go test` | pass |
| API with a real PostgreSQL 16 | `go test` + `CAMPUSFLOW_TEST_DATABASE_URL` | pass |
| Static analysis | `staticcheck`, `sqlc diff`, `gofmt` | clean |
| Web unit tests | Vitest | pass |
| Types | `tsc --noEmit` | clean |
| End to end (login → generate → move → approve → publish) | Playwright | pass |
| Accessibility | Playwright + axe, 48 checks | pass |

## 6. User guide (short)

1. **Admin** creates departments, programs, courses, sections, the term and course offerings.
2. **Teachers** set availability (hard) and preferences (soft) under *Availability*.
3. **Admin** clicks *Generate* on the term. The draft appears under *Timetables*.
4. Fix anything by hand with *Move session*; invalid moves are refused with the reason.
5. **Head of department** approves or rejects. **Admin** publishes; everyone affected is notified.
6. Exams, room bookings, equipment and maintenance each have their own page.

## 7. Limitations and future work

- Timetables are weekly; odd/even-week patterns are not modelled.
- The solver optimises a single weighted score; no multi-objective trade-off view.
- Load testing has not been done beyond a 20-section term.
- Free hosting tiers sleep when idle, so the first request can take up to a minute.
