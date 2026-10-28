import type { DashboardMetric, ScheduleItem } from "./types";

export function MetricCard({ metric }: { metric: DashboardMetric }) {
  const trend = metric.trend === "up" ? "↗" : metric.trend === "down" ? "↘" : "—";
  return <article className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm"><div className="flex items-center justify-between"><p className="text-sm text-slate-500">{metric.label}</p><span className="text-slate-400">{trend}</span></div><p className="mt-3 text-3xl font-semibold text-slate-900">{metric.value}</p><p className="mt-1 text-sm text-slate-500">{metric.detail}</p></article>;
}

export function StatusBadge({ status }: { status: ScheduleItem["status"] }) {
  const styles = { published: "bg-emerald-50 text-emerald-700", draft: "bg-amber-50 text-amber-700", conflict: "bg-rose-50 text-rose-700" };
  return <span className={`rounded-full px-2.5 py-1 text-xs font-medium ${styles[status]}`}>{status}</span>;
}

export function ScheduleTable({ items }: { items: ScheduleItem[] }) {
  if (!items.length) return <div className="rounded-xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-500">No scheduled classes found.</div>;
  return <div className="overflow-hidden rounded-xl border border-slate-200 bg-white"><table className="w-full text-left text-sm"><thead className="bg-slate-50 text-xs uppercase text-slate-500"><tr><th className="px-5 py-3">Course</th><th className="px-5 py-3">Faculty</th><th className="px-5 py-3">Time</th><th className="px-5 py-3">Room</th><th className="px-5 py-3">Status</th></tr></thead><tbody className="divide-y divide-slate-100">{items.map((item) => <tr key={item.id}><td className="px-5 py-4"><p className="font-medium text-slate-900">{item.course}</p><p className="text-xs text-slate-500">{item.section}</p></td><td className="px-5 py-4 text-slate-600">{item.faculty}</td><td className="px-5 py-4 text-slate-600"><p>{item.day}</p><p className="text-xs">{item.start}–{item.end}</p></td><td className="px-5 py-4 text-slate-600">{item.room}</td><td className="px-5 py-4"><StatusBadge status={item.status} /></td></tr>)}</tbody></table></div>;
}

export function DashboardHeader({ name }: { name: string }) { return <header className="mb-8 flex items-start justify-between"><div><p className="text-sm font-medium text-indigo-600">Operations overview</p><h1 className="mt-1 text-3xl font-semibold tracking-tight text-slate-950">Good morning, {name}</h1><p className="mt-2 text-slate-500">Here is what is happening across your institution.</p></div><button className="rounded-lg bg-indigo-600 px-4 py-2.5 text-sm font-medium text-white shadow-sm">Generate timetable</button></header>; }
