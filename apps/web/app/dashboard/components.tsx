import type { DashboardMetric, ScheduleItem } from "./types";

const trendStyles = {
  up: { icon: "↗", className: "bg-emerald-50 text-emerald-700" },
  down: { icon: "↘", className: "bg-rose-50 text-rose-700" },
  neutral: { icon: "→", className: "bg-slate-100 text-slate-600" },
};

export function MetricCard({ metric }: { metric: DashboardMetric }) {
  const trend = trendStyles[metric.trend ?? "neutral"];
  return (
    <article className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm transition-shadow hover:shadow-md">
      <div className="flex items-center justify-between">
        <p className="text-sm font-medium text-slate-500">{metric.label}</p>
        <span aria-hidden className={`grid size-7 place-items-center rounded-full text-sm ${trend.className}`}>{trend.icon}</span>
      </div>
      <p className="mt-3 text-3xl font-semibold tracking-tight text-slate-900">{metric.value}</p>
      <p className="mt-1 text-sm text-slate-500">{metric.detail}</p>
    </article>
  );
}

const statusStyles: Record<ScheduleItem["status"], string> = {
  published: "bg-emerald-50 text-emerald-700 ring-emerald-600/20",
  draft: "bg-amber-50 text-amber-700 ring-amber-600/20",
  conflict: "bg-rose-50 text-rose-700 ring-rose-600/20",
};

export function StatusBadge({ status }: { status: ScheduleItem["status"] }) {
  return <span className={`inline-flex rounded-full px-2.5 py-1 text-xs font-medium capitalize ring-1 ring-inset ${statusStyles[status]}`}>{status}</span>;
}

export function ScheduleTable({ items }: { items: ScheduleItem[] }) {
  if (!items.length) {
    return <div className="rounded-xl border border-dashed border-slate-300 bg-white p-10 text-center text-sm text-slate-500">No scheduled classes found.</div>;
  }
  return (
    <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white shadow-sm">
      <table className="w-full min-w-[640px] text-left text-sm">
        <thead className="bg-slate-50 text-xs font-medium uppercase tracking-wide text-slate-500">
          <tr>
            <th className="px-5 py-3">Course</th>
            <th className="px-5 py-3">Faculty</th>
            <th className="px-5 py-3">Time</th>
            <th className="px-5 py-3">Room</th>
            <th className="px-5 py-3">Status</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-slate-100">
          {items.map((item) => (
            <tr key={item.id} className="transition-colors hover:bg-slate-50">
              <td className="px-5 py-4">
                <p className="font-medium text-slate-900">{item.course}</p>
                <p className="text-xs text-slate-500">{item.section}</p>
              </td>
              <td className="px-5 py-4 text-slate-600">{item.faculty}</td>
              <td className="px-5 py-4 text-slate-600">
                <p>{item.day}</p>
                <p className="text-xs tabular-nums text-slate-500">{item.start}–{item.end}</p>
              </td>
              <td className="px-5 py-4 font-mono text-xs text-slate-600">{item.room}</td>
              <td className="px-5 py-4"><StatusBadge status={item.status} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function greetingFor(hour: number): string {
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

export function DashboardHeader({ greeting, name }: { greeting: string; name?: string }) {
  return (
    <header className="mb-8 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <p className="text-sm font-medium text-indigo-600">Operations overview</p>
        <h1 className="mt-1 text-2xl font-semibold tracking-tight text-slate-950 sm:text-3xl">{name ? `${greeting}, ${name}` : greeting}</h1>
      </div>
      <button className="shrink-0 self-start rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-medium text-white shadow-sm transition-colors hover:bg-indigo-500 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 sm:self-auto">
        Generate timetable
      </button>
    </header>
  );
}
