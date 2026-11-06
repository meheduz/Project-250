"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { buttonBase, buttonStyles } from "../../../../lib/styles";
import { api, errorMessage } from "../../../../lib/api";
import type { Data, ScheduleJob } from "../../../../lib/types";
import { ErrorBanner, Loading, PageHeader, Table } from "../../../ui";
import { EmptyState } from "../../dashboard/components";
import { JobStatusBadge, isPending } from "../status";
import { useTermName } from "../../../../lib/query";

export default function TimetablesPage() {
  const termName = useTermName();
  const jobs = useQuery({
    queryKey: ["schedule-jobs"],
    queryFn: () => api<Data<ScheduleJob[]>>("/schedules/jobs").then((b) => b.data ?? []),
    // Keep checking while the worker still has jobs to finish.
    refetchInterval: (query) => (query.state.data?.some(isPending) ? 3000 : false),
  });

  return (
    <>
      <PageHeader
        eyebrow="Timetables"
        title="Generation jobs"
        description="Generation jobs, solved in the background by the scheduler worker."
        action={
          <Link href="/timetables/jobs/new" className={`${buttonBase} ${buttonStyles.primary}`}>
            New job
          </Link>
        }
      />
      {jobs.isPending ? (
        <Loading />
      ) : jobs.error ? (
        <ErrorBanner message={errorMessage(jobs.error)} />
      ) : jobs.data.length === 0 ? (
        <EmptyState title="No timetable jobs yet." description="Start one with New job." />
      ) : (
        <Table head={["Job", "Term", "Status", "Created", "Finished"]}>
          {jobs.data.map((job) => (
            <tr key={job.id} className="hover:bg-slate-50">
              <td className="px-5 py-4">
                <Link href={`/timetables/jobs/${job.id}`} className="font-medium text-indigo-700 hover:underline">
                  #{job.id}
                </Link>
              </td>
              <td className="px-5 py-4 text-slate-600">{termName(job.term_id)}</td>
              <td className="px-5 py-4">
                <JobStatusBadge status={job.status} />
              </td>
              <td className="px-5 py-4 text-slate-600">{new Date(job.created_at).toLocaleString()}</td>
              <td className="px-5 py-4 text-slate-600">{job.finished_at ? new Date(job.finished_at).toLocaleString() : "—"}</td>
            </tr>
          ))}
        </Table>
      )}
    </>
  );
}
