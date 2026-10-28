import type { DashboardData, DashboardMetric, ScheduleItem } from "./types";

export type ScheduleFilter = { day?: string; status?: ScheduleItem["status"]; query?: string };

export function formatMetricValue(value: number, suffix = ""): string { return `${value.toLocaleString()}${suffix}`; }
export function percentage(value: number, total: number): number { if (total <= 0) return 0; return Math.round((value / total) * 100); }
export function metric(label: string, value: string, detail: string, trend: DashboardMetric["trend"] = "neutral"): DashboardMetric { return { label, value, detail, trend }; }
export function sortSchedule(items: ScheduleItem[]): ScheduleItem[] { return [...items].sort((a, b) => `${a.day}-${a.start}`.localeCompare(`${b.day}-${b.start}`)); }
export function filterSchedule(items: ScheduleItem[], filter: ScheduleFilter): ScheduleItem[] { const query = filter.query?.trim().toLowerCase(); return items.filter((item) => { if (filter.day && item.day !== filter.day) return false; if (filter.status && item.status !== filter.status) return false; if (query && ![item.course, item.section, item.faculty, item.room].some((value) => value.toLowerCase().includes(query))) return false; return true; }); }
export function scheduleDays(items: ScheduleItem[]): string[] { return [...new Set(items.map((item) => item.day))]; }
export function scheduleStatuses(items: ScheduleItem[]): ScheduleItem["status"][] { return [...new Set(items.map((item) => item.status))]; }
export function countByStatus(items: ScheduleItem[]): Record<ScheduleItem["status"], number> { return items.reduce((result, item) => { result[item.status] += 1; return result; }, { published: 0, draft: 0, conflict: 0 }); }
export function countByDay(items: ScheduleItem[]): Record<string, number> { return items.reduce<Record<string, number>>((result, item) => { result[item.day] = (result[item.day] ?? 0) + 1; return result; }, {}); }
export function hasConflicts(items: ScheduleItem[]): boolean { return items.some((item) => item.status === "conflict"); }
export function publishedItems(items: ScheduleItem[]): ScheduleItem[] { return items.filter((item) => item.status === "published"); }
export function draftItems(items: ScheduleItem[]): ScheduleItem[] { return items.filter((item) => item.status === "draft"); }
export function conflictItems(items: ScheduleItem[]): ScheduleItem[] { return items.filter((item) => item.status === "conflict"); }
export function cloneDashboard(data: DashboardData): DashboardData { return { metrics: data.metrics.map((item) => ({ ...item })), schedule: data.schedule.map((item) => ({ ...item })), announcements: [...data.announcements] }; }
export function mergeDashboard(base: DashboardData, update: Partial<DashboardData>): DashboardData { return { metrics: update.metrics ?? base.metrics, schedule: update.schedule ?? base.schedule, announcements: update.announcements ?? base.announcements }; }
export function emptyState(message = "No data available"): DashboardData { return { metrics: [metric("Status", "—", message)], schedule: [], announcements: [] }; }

export function validateScheduleItem(item: ScheduleItem): string[] { const errors: string[] = []; if (!item.id) errors.push("id is required"); if (!item.course) errors.push("course is required"); if (!item.section) errors.push("section is required"); if (!item.faculty) errors.push("faculty is required"); if (!item.room) errors.push("room is required"); if (!item.day) errors.push("day is required"); if (!item.start || !item.end) errors.push("time is required"); return errors; }
export function validateDashboard(data: DashboardData): string[] { return data.schedule.flatMap(validateScheduleItem); }
export function isReady(data: DashboardData): boolean { return validateDashboard(data).length === 0; }
export function nextStatus(status: ScheduleItem["status"]): ScheduleItem["status"] { if (status === "draft") return "published"; if (status === "published") return "conflict"; return "draft"; }
export function updateStatus(items: ScheduleItem[], id: string, status: ScheduleItem["status"]): ScheduleItem[] { return items.map((item) => item.id === id ? { ...item, status } : item); }
export function removeScheduleItem(items: ScheduleItem[], id: string): ScheduleItem[] { return items.filter((item) => item.id !== id); }
export function addScheduleItem(items: ScheduleItem[], item: ScheduleItem): ScheduleItem[] { return items.some((existing) => existing.id === item.id) ? items : [...items, item]; }
export function announcementsFor(data: DashboardData, query: string): string[] { const normalized = query.trim().toLowerCase(); return normalized ? data.announcements.filter((item) => item.toLowerCase().includes(normalized)) : data.announcements; }
export function metricFor(data: DashboardData, label: string): DashboardMetric | undefined { return data.metrics.find((item) => item.label === label); }
export function scheduleSummary(items: ScheduleItem[]): string { const count = items.length; if (!count) return "No classes scheduled"; return `${count} ${count === 1 ? "class" : "classes"} scheduled`; }
export function conflictSummary(items: ScheduleItem[]): string { const count = conflictItems(items).length; return count ? `${count} conflict${count === 1 ? "" : "s"} require review` : "No scheduling conflicts"; }

export const defaultFilter: ScheduleFilter = {};
export const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
export const statuses: ScheduleItem["status"][] = ["published", "draft", "conflict"];
