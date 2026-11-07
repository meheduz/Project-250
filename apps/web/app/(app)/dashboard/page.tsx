"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { api } from "../../../lib/api";
import { useSession } from "../../../lib/session";
import { hasRole, schedulerRoles, type Data, type Facility, type ScheduleJob } from "../../../lib/types";
import { ErrorBanner } from "../../ui";
import { Activity } from "./activity";
import { EmptyState, MetricCard } from "./components";
import { LiveDashboardHeader } from "./greeting";
import type { DashboardMetric } from "./types";
import { useTermName } from "../../../lib/query";

function plural(count: number, one: string, many: string): string {
  return `${count} ${count === 1 ? one : many}`;
}

export default function DashboardPage() {
  const termName = useTermName();
  const session = useSession();
  const canSchedule = hasRole(session.data?.role, schedulerRoles);
  const rooms = useQuery({ queryKey: ["facilities"], queryFn: () => api<Data<Facility[]>>("/facilities").then((b) => b.data ?? []) });
  const jobs = useQuery({
    queryKey: ["schedule-jobs"],
    queryFn: () => api<Data<ScheduleJob[]>>("/schedules/jobs").then((b) => b.data ?? []),
    enabled: canSchedule,
  });

  const metrics: DashboardMetric[] = [];
  if (rooms.data) {
    const active = rooms.data.filter((room) => room.is_active);
    metrics.push({ label: "Rooms", value: String(active.length), detail: plural(active.filter((room) => room.is_laboratory).length, "laboratory", "laboratories") });
    metrics.push({ label: "Total seats", value: active.reduce((sum, room) => sum + room.capacity, 0).toLocaleString(), detail: "Across active rooms" });
  }
  if (jobs.data) {
    metrics.push({ label: "Timetable jobs", value: String(jobs.data.length), detail: `${jobs.data.filter((job) => job.status === "completed").length} completed` });
    const waiting = jobs.data.filter((job) => job.status === "queued" || job.status === "running").length;
    metrics.push({ label: "In progress", value: String(waiting), detail: "Queued or running" });
  }

  const latest = jobs.data?.find((job) => job.status === "completed");
  // The job list leaves results out, so the latest one is read on its own.
  const latestDetail = useQuery({
    queryKey: ["schedule-job", String(latest?.id)],
    queryFn: () => api<Data<ScheduleJob>>(`/schedules/jobs/${latest?.id}`).then((b) => b.data),
    enabled: latest !== undefined,
  });
  const placed = latestDetail.data?.result?.assignments.length;

  return (
    <>
      <LiveDashboardHeader />
      {rooms.error ? <ErrorBanner message={`Could not load rooms: ${rooms.error.message}`} /> : null}
      <section aria-labelledby="metrics-heading" className="mt-2">
        <h2 id="metrics-heading" className="mb-4 text-lg font-semibold text-slate-900">
          Overview
        </h2>
        {metrics.length > 0 ? (
          <div className="tinted grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {metrics.map((metric) => (
              <MetricCard key={metric.label} metric={metric} />
            ))}
          </div>
        ) : rooms.isPending ? (
          <div className="h-32 animate-pulse rounded-xl bg-slate-200/60" />
        ) : (
          <EmptyState title="No metrics available." description="Add rooms to see capacity figures here." />
        )}
      </section>
      {canSchedule ? (
        <section aria-labelledby="timetable-heading" className="mt-10">
          <h2 id="timetable-heading" className="mb-4 text-lg font-semibold text-slate-900">
            Latest timetable
          </h2>
          {latest ? (
            <Link href={`/timetables/jobs/${latest.id}`} className="block rounded-2xl border border-slate-200 bg-white p-5 shadow-sm transition-shadow hover:shadow-md">
              <p className="text-sm font-medium text-slate-900">
                Job #{latest.id} · {termName(latest.term_id)}
              </p>
              <p className="mt-1 text-sm text-slate-500">
                {placed === undefined ? "" : `${plural(placed, "session", "sessions")} placed · `}finished {new Date(latest.finished_at ?? latest.created_at).toLocaleString()}
              </p>
            </Link>
          ) : (
            <EmptyState title="No timetable generated yet." description="Generated timetables appear here once a job completes." />
          )}
        </section>
      ) : null}
      <Activity />
    </>
  );
}
