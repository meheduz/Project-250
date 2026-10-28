export type DashboardMetric = { label: string; value: string; detail: string; trend?: "up" | "down" | "neutral" };
export type ScheduleItem = { id: string; course: string; section: string; faculty: string; room: string; day: string; start: string; end: string; status: "published" | "draft" | "conflict" };
export type DashboardData = { metrics: DashboardMetric[]; schedule: ScheduleItem[]; announcements: string[] };

export const emptyDashboard: DashboardData = { metrics: [], schedule: [], announcements: [] };
export const defaultMetrics: DashboardMetric[] = [
  { label: "Active courses", value: "128", detail: "Across 6 departments", trend: "up" },
  { label: "Room utilization", value: "78%", detail: "Up 6% this semester", trend: "up" },
  { label: "Faculty workload", value: "84%", detail: "Within target range", trend: "neutral" },
  { label: "Open conflicts", value: "3", detail: "Requires review", trend: "down" },
];
export const defaultSchedule: ScheduleItem[] = [
  { id: "1", course: "Algorithms", section: "CSE-A", faculty: "Dr. Rahman", room: "A-301", day: "Monday", start: "09:00", end: "10:30", status: "published" },
  { id: "2", course: "Database Systems", section: "CSE-B", faculty: "Dr. Karim", room: "Lab-2", day: "Monday", start: "11:00", end: "12:30", status: "draft" },
  { id: "3", course: "Operating Systems", section: "CSE-A", faculty: "Dr. Hasan", room: "B-204", day: "Tuesday", start: "10:00", end: "11:30", status: "published" },
];
