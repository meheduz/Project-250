"use client";

import { useQuery } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { useSession } from "../../../lib/session";
import { ApiError, api, errorMessage } from "../../../lib/api";
import { useEnrolment, useList } from "../../../lib/query";
import type { Data, Offering, Term, Timetable } from "../../../lib/types";
import { ErrorBanner, Loading, PageHeader, Select } from "../../ui";
import { EmptyState } from "../dashboard/components";
import { TimetableGrid } from "../timetables/grid";

function Schedule() {
  const router = useRouter();
  const params = useSearchParams();
  const terms = useList<Term>("/terms");
  // Without a term in the address, show the latest one.
  const term = Number(params.get("term")) || terms.data?.[0]?.id || 1;
  const name = terms.data?.find((item) => item.id === term)?.name ?? `Term ${term}`;

  // A student's own section, or the classes a teacher takes.
  const userId = useSession().data?.user_id;
  const enrolment = useEnrolment().data;
  const offerings = useList<Offering>(`/offerings?term_id=${term}`).data ?? [];
  const own = new Set(offerings.filter((item) => item.section_id === enrolment?.section_id || item.faculty_id === userId).map((item) => item.id));
  const [everyone, setEveryone] = useState(false);
  const narrowed = own.size > 0 && !everyone;

  const timetable = useQuery({
    queryKey: ["published-timetable", term],
    queryFn: () =>
      api<Data<Timetable>>(`/terms/${term}/timetable`)
        .then((b) => b.data)
        .catch((error: unknown) => {
          // 404 means nothing is published for the term yet.
          if (error instanceof ApiError && error.status === 404) return null;
          throw error;
        }),
  });

  const sessions = (timetable.data?.sessions ?? []).filter((session) => !narrowed || own.has(session.offering_id));

  return (
    <>
      <PageHeader eyebrow="Schedule" title={`${name} timetable`} description="The timetable currently published for the term." />
      {terms.data?.length ? (
        <div className="mb-6 w-64">
          <label htmlFor="term" className="mb-1.5 block text-sm font-medium text-slate-700">
            Term
          </label>
          <Select id="term" value={term} onChange={(event) => router.replace(`/schedule?term=${event.target.value}`)}>
            {terms.data.map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </Select>
        </div>
      ) : null}
      {timetable.isPending ? (
        <Loading />
      ) : timetable.error ? (
        <ErrorBanner message={errorMessage(timetable.error)} />
      ) : timetable.data === null ? (
        <EmptyState title="No timetable published for this term." description="It appears here once a reviewed timetable is published." />
      ) : (
        <>
          <p className="mb-4 text-sm text-slate-500">
            {sessions.length} {narrowed ? "of your " : ""}sessions · published {new Date(timetable.data.published_at ?? timetable.data.updated_at).toLocaleString()}
          </p>
          {own.size > 0 ? (
            <label className="mb-4 flex items-center gap-2 text-sm text-slate-700">
              <input type="checkbox" className="size-4 rounded border-slate-300" checked={everyone} onChange={(event) => setEveryone(event.target.checked)} />
              Show every class
            </label>
          ) : null}
          <TimetableGrid sessions={sessions} termId={term} />
        </>
      )}
    </>
  );
}

export default function SchedulePage() {
  return (
    <Suspense fallback={<Loading />}>
      <Schedule />
    </Suspense>
  );
}
