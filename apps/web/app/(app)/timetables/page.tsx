"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { buttonBase, buttonStyles } from "../../../lib/styles";
import { api, errorMessage } from "../../../lib/api";
import { useTermName } from "../../../lib/query";
import type { Data, Timetable } from "../../../lib/types";
import { ErrorBanner, Loading, PageHeader, Table } from "../../ui";
import { EmptyState } from "../dashboard/components";
import { TimetableStatusBadge } from "./status";

export default function TimetablesPage() {
  const termName = useTermName();
  const timetables = useQuery({
    queryKey: ["timetables"],
    queryFn: () => api<Data<Timetable[]>>("/timetables").then((b) => b.data ?? []),
  });

  return (
    <>
      <PageHeader
        eyebrow="Scheduling"
        title="Timetables"
        description="Drafts are reviewed, then approved ones are published for everyone to see."
        action={
          <div className="flex flex-wrap gap-3">
            <Link href="/timetables/jobs" className={`${buttonBase} ${buttonStyles.secondary}`}>
              Generation jobs
            </Link>
            <Link href="/timetables/jobs/new" className={`${buttonBase} ${buttonStyles.primary}`}>
              Generate a timetable
            </Link>
          </div>
        }
      />
      {timetables.isPending ? (
        <Loading />
      ) : timetables.error ? (
        <ErrorBanner message={errorMessage(timetables.error)} />
      ) : timetables.data.length === 0 ? (
        <EmptyState title="No timetables yet." description="Use Generate a timetable, then create a draft from the finished job." />
      ) : (
        <Table head={["Timetable", "Term", "Status", "Sessions", "Updated"]}>
          {timetables.data.map((item) => (
            <tr key={item.id} className="hover:bg-slate-50">
              <td className="px-5 py-4">
                <Link href={`/timetables/${item.id}`} className="font-medium text-indigo-700 hover:underline">
                  #{item.id}
                </Link>
                <p className="text-xs text-slate-500">from job #{item.job_id}</p>
              </td>
              <td className="px-5 py-4 text-slate-600">{termName(item.term_id)}</td>
              <td className="px-5 py-4">
                <TimetableStatusBadge status={item.status} />
              </td>
              <td className="px-5 py-4 tabular-nums text-slate-600">{item.session_count}</td>
              <td className="px-5 py-4 text-slate-600">{new Date(item.updated_at).toLocaleString()}</td>
            </tr>
          ))}
        </Table>
      )}
    </>
  );
}
