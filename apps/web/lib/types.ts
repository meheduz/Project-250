export const roles = ["super_admin", "department_admin", "hod", "faculty", "student", "facility_manager"] as const;
export type Role = (typeof roles)[number];

export const roleLabels: Record<Role, string> = {
  super_admin: "Super admin",
  department_admin: "Department admin",
  hod: "Head of department",
  faculty: "Faculty",
  student: "Student",
  facility_manager: "Facility manager",
};

// These mirror the role checks in the API, which remains the authority; the
// web app only uses them to hide pages and buttons a user cannot use.
export const userAdminRoles: Role[] = ["super_admin", "department_admin", "hod"];
export const schedulerRoles: Role[] = ["super_admin", "department_admin", "hod"];
export const userCreatorRoles: Role[] = ["super_admin", "department_admin"];
export const reviewerRoles: Role[] = ["super_admin", "department_admin"];
// approverRoles may approve or reject drafts; only reviewerRoles publish.
export const approverRoles: Role[] = ["super_admin", "department_admin", "hod"];
export const facilityManagerRoles: Role[] = ["super_admin", "department_admin", "facility_manager"];
export const reportRoles: Role[] = ["super_admin", "department_admin", "hod", "facility_manager"];
// Roles that can run at least one kind of CSV import; the API decides which.
export const importRoles: Role[] = ["super_admin", "department_admin", "hod", "facility_manager"];
// routineStaffRoles may open any section's weekly routine; students and
// teachers see only their own sections'.
export const routineStaffRoles: Role[] = ["super_admin", "department_admin", "hod"];
export const teachingRoles: Role[] = ["super_admin", "department_admin", "hod", "faculty"];

export function hasRole(role: string | undefined, allowed: Role[]): boolean {
  return role !== undefined && (allowed as string[]).includes(role);
}

// The roles whose accounts this role may manage and hand out.
export function manageableRoles(actor: string | undefined): Role[] {
  if (actor === "super_admin") return [...roles];
  if (actor === "department_admin") return roles.filter((role) => role !== "super_admin" && role !== "department_admin");
  if (actor === "hod") return ["faculty", "student"];
  return [];
}

export type Session = { user_id: string; role: Role };

export type User = {
  id: string;
  email: string;
  full_name: string;
  role: Role;
  department_id?: number;
  active: boolean;
  created_at: string;
  updated_at: string;
};

export type Facility = {
  id: number;
  name: string;
  code: string;
  capacity: number;
  is_laboratory: boolean;
  is_active: boolean;
};

export type Reservation = {
  id: number;
  facility_id: number;
  reserved_by: string;
  starts_at: string;
  ends_at: string;
  purpose: string;
  // A student's booking is "pending" until a facility manager or
  // administrator approves it; it still holds its time meanwhile.
  status: "pending" | "approved";
  facility_name?: string;
  facility_code?: string;
  requester_name?: string;
};

// bookingNeedsApproval mirrors the API: students' bookings wait for a manager.
export function bookingNeedsApproval(role: string | undefined): boolean {
  return role === "student";
}

export type Slot = { weekday: number; start: number; end: number; room_id: number };

export type JobStatus = "queued" | "running" | "completed" | "failed";

export type ScheduleJob = {
  id: number;
  term_id: number;
  requested_by: string;
  status: JobStatus;
  error?: string;
  attempts: number;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  result?: { score: number; assignments: Assignment[] };
};

export type TimetableStatus = "draft" | "approved" | "rejected" | "published" | "archived";

export type Assignment = { offering_id: number; slot: Slot };

export type Timetable = {
  id: number;
  job_id: number;
  term_id: number;
  status: TimetableStatus;
  score: number;
  session_count: number;
  sessions?: Assignment[];
  created_by: string;
  reviewed_by?: string;
  reviewed_at?: string;
  review_note?: string;
  published_by?: string;
  published_at?: string;
  created_at: string;
  updated_at: string;
};

export type School = { id: number; name: string; code: string };
// A school_id of 0 means none.
export type Department = {
  id: number;
  name: string;
  code: string;
  school_id: number;
  kind: "department" | "institute";
  // The most weekly sessions any of its teachers may be given; null for none.
  max_weekly_sessions?: number | null;
};
export type Program = { id: number; department_id: number; name: string; code: string; level: string; semesters: number };
export type Course = { id: number; department_id: number; code: string; title: string; credits: number; requires_lab: boolean };
export type Section = { id: number; program_id: number; name: string; semester: number; student_count: number; session: string };
export type Term = { id: number; name: string; starts_on: string; ends_on: string };
export type AcademicEvent = { id: number; term_id: number; name: string; kind: string; date: string };
export type Offering = {
  id: number;
  term_id: number;
  course_id: number;
  section_id: number;
  faculty_id: string;
  weekly_sessions: number;
  course_code: string;
  course_title: string;
  program_code: string;
  section_name: string;
  session: string;
  faculty_name: string;
};
export type Student = { id: string; full_name: string; email: string; registration_no: string; section_id: number };
export type Enrolment = {
  registration_no: string;
  section_id: number;
  section_name: string;
  session: string;
  semester: number;
  program_code: string;
  program_name: string;
  department_name: string;
};
export type Teacher = {
  id: string;
  full_name: string;
  email: string;
  max_weekly_sessions: number | null;
  department_max_weekly_sessions: number | null;
  // The limit that applies: the lower of the two, or 18 when neither is set.
  weekly_limit: number;
};

export const defaultWeeklyLimit = 18;

// limitSource says where a teacher's weekly limit comes from.
export function limitSource(row: { max_weekly_sessions: number | null; department_max_weekly_sessions: number | null; weekly_limit: number }): string {
  if (row.max_weekly_sessions === null && row.department_max_weekly_sessions === null) return "default";
  if (row.department_max_weekly_sessions !== null && row.weekly_limit === row.department_max_weekly_sessions && row.max_weekly_sessions !== row.weekly_limit) return "department";
  return "own";
}
export type Preference = {
  user_id: string;
  preferred_weekdays: number[];
  preferred_start: number | null;
  preferred_end: number | null;
  weight: number;
};
export type AvailabilityWindow = { id: number; weekday: number; start_minute: number; end_minute: number };
export type Exam = {
  id: number;
  offering_id: number;
  section_id: number;
  facility_id: number;
  starts_at: string;
  ends_at: string;
  status: "draft" | "published" | "cancelled";
  course_code: string;
  course_title: string;
  program_code: string;
  section_name: string;
  session: string;
  room_name: string;
};
export type Equipment = {
  id: number;
  asset_tag: string;
  name: string;
  category: string;
  state: "available" | "borrowed" | "maintenance" | "retired";
  loan_id: number | null;
  due_at: string | null;
  borrower_name: string | null;
  borrower_id: string;
};
export type Loan = {
  id: number;
  asset_tag: string;
  name: string;
  borrower_id: string;
  borrower_name: string;
  checked_out_at: string;
  due_at: string;
  returned_at: string | null;
};
export type MaintenanceRequest = {
  id: number;
  room_name: string;
  reporter_name: string;
  assignee_id: string;
  assignee_name: string | null;
  title: string;
  description: string;
  priority: string;
  status: "open" | "assigned" | "in_progress" | "resolved" | "closed";
  resolution: string;
  created_at: string;
};
export type Notification = { id: number; kind: string; title: string; message: string; read_at: string | null; created_at: string };
export type AuditEntry = { id: number; actor_name: string | null; method: string; route: string; path: string; status: number; created_at: string };

export type Data<T> = { data: T };

export type CalendarFeed = { active: boolean; created_at?: string; last_used_at?: string; token?: string };

export type ImportColumn = { name: string; required: boolean; hint: string };
export type ImportKind = { name: string; label: string; description: string; columns: ImportColumn[] };
export type ImportResult = { kind: string; dry_run: boolean; saved: boolean; rows: number; created: number; updated: number; errors: { line: number; message: string }[] };

export type RoutineEntry = {
  offering_id: number;
  weekday: number;
  start: number;
  end: number;
  course_code: string;
  course_title: string;
  teacher: string;
  room_code: string;
  room_name: string;
};
export type Routine = {
  section: { id: number; label: string; program_name: string; department_name: string; semester: number };
  term: { id: number; name: string };
  published_at: string;
  periods: { start: number; end: number }[];
  days: { weekday: number; name: string; cells: RoutineEntry[][] }[];
  entries: RoutineEntry[];
};
export type RoutineChoice = { section_id: number; label: string };
