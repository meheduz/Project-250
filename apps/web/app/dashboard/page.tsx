import { DashboardHeader, MetricCard, ScheduleTable, greetingFor } from "./components";
import type { DashboardMetric, ScheduleItem } from "./types";

export default function DashboardPage() {
  // Not connected to the API yet, so there is no data to show.
  const metrics: DashboardMetric[] = [];
  const schedule: ScheduleItem[] = [];

  return (
    <main className="flex-1 px-4 py-8 sm:px-8">
      <div className="mx-auto max-w-7xl">
        <DashboardHeader greeting={greetingFor(new Date().getHours())} />
        {metrics.length > 0 ? (
          <section className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {metrics.map((metric) => <MetricCard key={metric.label} metric={metric} />)}
          </section>
        ) : (
          <div className="rounded-xl border border-dashed border-slate-300 bg-white p-10 text-center text-sm text-slate-500">No metrics available.</div>
        )}
        <section className="mt-10">
          <div className="mb-4">
            <h2 className="text-lg font-semibold text-slate-900">Upcoming schedule</h2>
            <p className="text-sm text-slate-500">Published and draft timetable items.</p>
          </div>
          <ScheduleTable items={schedule} />
        </section>
      </div>
    </main>
  );
}
