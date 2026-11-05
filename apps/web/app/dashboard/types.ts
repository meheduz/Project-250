export type DashboardMetric = { label: string; value: string; detail: string; trend?: "up" | "down" | "neutral" };
export type ScheduleItem = { id: string; course: string; section: string; faculty: string; room: string; day: string; start: string; end: string; status: "published" | "draft" | "conflict" };
