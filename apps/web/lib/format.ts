export const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

// The week as it runs on campus, Sunday first, as day numbers (1 = Monday,
// 7 = Sunday).
export const campusWeek = [7, 1, 2, 3, 4, 5, 6];

// weekOrder sorts day numbers into campusWeek order.
export function weekOrder(a: number, b: number): number {
  return (a % 7) - (b % 7);
}

export function weekdayName(day: number): string {
  return weekdays[day - 1] ?? `Day ${day}`;
}

// Minutes after midnight as HH:MM.
export function clock(minutes: number): string {
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
}

export function minutesOf(time: string): number {
  const [hours, minutes] = time.split(":").map(Number);
  return hours * 60 + minutes;
}

// Timetables generated from typed-in data may use plain period numbers; those
// generated from term data use minutes, which are always at least an hour in.
export function slotTime(start: number, end: number): string {
  return start >= 60 && end <= 1440 ? `${clock(start)}–${clock(end)}` : `${start}–${end}`;
}

export function dateTime(value: string): string {
  return new Date(value).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

// label turns a stored value such as in_progress into words.
export function label(value: string): string {
  const words = value.replaceAll("_", " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

const verbs: Record<string, string> = { POST: "Created", PATCH: "Updated", PUT: "Updated", DELETE: "Deleted" };
const actions: Record<string, string> = {
  login: "Signed in",
  logout: "Signed out",
  deactivate: "Deactivated",
  password: "Changed password of",
  approve: "Approved",
  reject: "Rejected",
  publish: "Published",
  cancel: "Cancelled",
  checkout: "Checked out",
  return: "Returned",
  state: "Changed state of",
  assign: "Assigned",
  start: "Started",
  resolve: "Resolved",
  close: "Closed",
  read: "Read",
  "read-all": "Read all",
  generate: "Generated timetable for",
};
const things: Record<string, string> = {
  users: "user",
  facilities: "room",
  reservations: "booking",
  departments: "department",
  programs: "program",
  courses: "course",
  sections: "section",
  terms: "term",
  events: "calendar entry",
  offerings: "offering",
  faculty: "teacher",
  availability: "availability window",
  workload: "workload limit",
  exams: "exam",
  equipment: "item",
  loans: "loan",
  maintenance: "maintenance request",
  notifications: "notification",
  announcements: "announcement",
  timetables: "timetable",
  jobs: "generation job",
  auth: "account",
  schools: "school",
  students: "enrolment",
};

// describeChange words an audit entry from its method and route pattern, such
// as POST /api/v1/exams/:id/publish. Unknown routes are shown as they are.
export function describeChange(method: string, route: string): string {
  const parts = route.replace(/^\/api\/v1\//, "").split("/").filter((part) => !part.startsWith(":"));
  const last = parts[parts.length - 1] ?? "";
  if (last === "login" || last === "logout") return actions[last];
  if (route.endsWith("/auth/password")) return "Changed their password";
  const action = actions[last];
  const thing = things[action ? parts[parts.length - 2] : last];
  const verb = action ?? verbs[method];
  return thing && verb ? `${verb} ${thing}` : `${method} ${route}`;
}

// sectionName tells apart sections that share a name across admission sessions.
export function sectionName(row: { program_code: string; section_name: string; session: string }): string {
  return `${row.program_code} ${row.section_name}${row.session ? ` (${row.session})` : ""}`;
}

export const levels = [
  { value: "undergraduate", label: "Undergraduate" },
  { value: "masters", label: "Master's" },
  { value: "mphil", label: "MPhil" },
  { value: "phd", label: "PhD" },
];
