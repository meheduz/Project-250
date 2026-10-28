import { DashboardHeader, MetricCard, ScheduleTable } from "./components";
import { defaultMetrics, defaultSchedule } from "./types";

export default function DashboardPage() {
  return <main className="min-h-screen bg-slate-50 px-6 py-10"><div className="mx-auto max-w-7xl"><DashboardHeader name="Administrator" /><section className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">{defaultMetrics.map((metric) => <MetricCard key={metric.label} metric={metric} />)}</section><section className="mt-10"><div className="mb-4 flex items-center justify-between"><div><h2 className="text-lg font-semibold text-slate-900">Upcoming schedule</h2><p className="text-sm text-slate-500">The latest published and draft timetable items.</p></div><button className="text-sm font-medium text-indigo-600">View all</button></div><ScheduleTable items={defaultSchedule} /></section></div></main>;
}
