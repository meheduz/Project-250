import { eyebrowStyle } from "../../../lib/styles";
import type { DashboardMetric, ScheduleItem } from "./types";

const trendStyles = {
  up: { icon: "↗", className: "bg-emerald-50 text-emerald-700" },
  down: { icon: "↘", className: "bg-rose-50 text-rose-700" },
  neutral: { icon: "→", className: "bg-slate-100 text-slate-600" },
};

export function MetricCard({ metric }: { metric: DashboardMetric }) {
  const trend = metric.trend ? trendStyles[metric.trend] : undefined;
  return (
    <article className="rounded-2xl border-2 border-white bg-white p-5 shadow-sm transition-shadow hover:shadow-md">
      <div className="flex items-center justify-between">
        <p className="text-sm font-medium text-slate-500">{metric.label}</p>
        {trend ? <span aria-hidden className={`grid size-7 place-items-center rounded-full text-sm ${trend.className}`}>{trend.icon}</span> : null}
      </div>
      <p className="mt-3 text-3xl font-extrabold tracking-tight text-slate-900">{metric.value}</p>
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
    return <EmptyState title="No scheduled classes found." description="Classes appear here once a timetable has been generated and published." />;
  }
  return (
    <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white shadow-sm">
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
    <header className="mb-8">
      <p className={eyebrowStyle}>Operations overview</p>
      <h1 className="mt-2 text-2xl font-extrabold text-slate-900 sm:text-3xl">{name ? `${greeting}, ${name}` : greeting}</h1>
    </header>
  );
}

export function EmptyState({ title, description }: { title: string; description: string }) {
  return (
    <div className="flex flex-col items-center rounded-2xl border-2 border-dashed border-slate-300 bg-white px-6 py-12 text-center">
      <span aria-hidden className="grid size-10 place-items-center rounded-2xl bg-indigo-50 text-indigo-600">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" className="size-5">
          <rect x="3" y="4" width="18" height="17" rx="2" />
          <path d="M3 9h18M8 2v4M16 2v4" />
        </svg>
      </span>
      <p className="mt-4 text-sm font-medium text-slate-900">{title}</p>
      <p className="mt-1 max-w-sm text-sm text-slate-500">{description}</p>
    </div>
  );
}
