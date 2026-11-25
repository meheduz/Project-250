"use client";

import { useQuery } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense } from "react";
import { ApiError, api, errorMessage } from "../../../lib/api";
import { useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { hasRole, routineStaffRoles, type Data, type Program, type Routine, type RoutineChoice, type Section, type Term } from "../../../lib/types";
import { ErrorBanner, Loading, PageHeader, Select } from "../../ui";
import { EmptyState } from "../dashboard/components";
import { RoutineTable } from "./table";

function Courses({ routine }: { routine: Routine }) {
  const courses = new Map<string, { title: string; teacher: string; count: number }>();
  for (const entry of routine.entries) {
    const item = courses.get(entry.course_code) ?? { title: entry.course_title, teacher: entry.teacher, count: 0 };
    item.count++;
    courses.set(entry.course_code, item);
  }
  return (
    <ul className="mt-4 grid gap-2 text-sm text-slate-600 sm:grid-cols-2">
      {[...courses.entries()]
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([code, item]) => (
          <li key={code}>
            <span className="font-medium text-slate-900">{code}</span> {item.title} · {item.teacher} · {item.count} a week
          </li>
        ))}
    </ul>
  );
}

function RoutineView() {
  const router = useRouter();
  const params = useSearchParams();
  const role = useSession().data?.role;
  const staff = hasRole(role, routineStaffRoles);
  const terms = useList<Term>("/terms");
  const term = Number(params.get("term")) || terms.data?.[0]?.id || 0;

  // Students and teachers pick from their own sections; staff from all.
  const mine = useQuery({
    queryKey: ["/me/routines", term],
    queryFn: () => api<Data<RoutineChoice[]>>(`/me/routines?term_id=${term}`).then((b) => b.data ?? []),
    enabled: term > 0,
  });
  const sections = useList<Section>("/sections", staff).data ?? [];
  const programs = useList<Program>("/programs", staff).data ?? [];
  const programCode = (id: number) => programs.find((item) => item.id === id)?.code ?? "";
  const all: RoutineChoice[] = sections.map((item) => ({ section_id: item.id, label: `${programCode(item.program_id)} ${item.name}${item.session ? ` (${item.session})` : ""}`.trim() }));
  const own = mine.data ?? [];
  const choices = staff ? [...own, ...all.filter((item) => !own.some((o) => o.section_id === item.section_id))] : own;
  const section = Number(params.get("section")) || choices[0]?.section_id || 0;

  const routine = useQuery({
    queryKey: ["routine", section, term],
    queryFn: () =>
      api<Data<Routine>>(`/sections/${section}/routine?term_id=${term}`)
        .then((b) => b.data)
        .catch((error: unknown) => {
          // 404 means nothing is published for the term yet.
          if (error instanceof ApiError && error.status === 404) return null;
          throw error;
        }),
    enabled: section > 0 && term > 0,
  });

  const go = (next: { term?: number; section?: number }) =>
    router.replace(`/routine?term=${next.term ?? term}&section=${next.section ?? section}`);

  return (
    <>
      <PageHeader
        eyebrow="Schedule"
        title="Weekly routine"
        description="Each section's classes for the week, from the published timetable."
        action={
          routine.data ? (
            <a
              href={`/api/v1/sections/${section}/routine/pdf?term_id=${term}`}
              className="inline-flex items-center rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white shadow-sm hover:bg-indigo-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500 focus-visible:ring-offset-2"
            >
              Download PDF
            </a>
          ) : null
        }
      />
      <div className="mb-6 flex flex-wrap gap-4">
        {terms.data?.length ? (
          <div className="w-64">
            <label htmlFor="term" className="mb-1.5 block text-sm font-medium text-slate-700">
              Term
            </label>
            <Select id="term" value={term} onChange={(event) => go({ term: Number(event.target.value) })}>
              {terms.data.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </Select>
          </div>
        ) : null}
        {choices.length > 1 ? (
          <div className="w-64">
            <label htmlFor="section" className="mb-1.5 block text-sm font-medium text-slate-700">
              Section
            </label>
            <Select id="section" value={section} onChange={(event) => go({ section: Number(event.target.value) })}>
              {choices.map((item) => (
                <option key={item.section_id} value={item.section_id}>
                  {item.label}
                </option>
              ))}
            </Select>
          </div>
        ) : null}
      </div>
      {terms.isPending || (term > 0 && mine.isPending) ? (
        <Loading />
      ) : terms.error || mine.error ? (
        <ErrorBanner message={errorMessage(terms.error ?? mine.error)} />
      ) : !term ? (
        <EmptyState title="No terms yet." description="The routine appears once a term has a published timetable." />
      ) : !section ? (
        <EmptyState
          title="No section to show."
          description={
            role === "student"
              ? "You are not enrolled in a section yet; ask your department office."
              : role === "faculty"
                ? "You do not teach any section this term."
                : "Routines are shown to each section's students and teachers, and to department staff."
          }
        />
      ) : routine.isPending ? (
        <Loading />
      ) : routine.error ? (
        <ErrorBanner message={routine.error instanceof ApiError && routine.error.status === 403 ? "Only this section's students and teachers can see its routine." : errorMessage(routine.error)} />
      ) : routine.data === null ? (
        <EmptyState title="No timetable published for this term." description="The routine appears here once a reviewed timetable is published." />
      ) : (
        <>
          <h2 className="text-lg font-semibold text-slate-900">{routine.data.section.label}</h2>
          <p className="mb-4 text-sm text-slate-500">
            {[routine.data.section.department_name, routine.data.section.program_name, routine.data.term.name].filter(Boolean).join(" · ")} · published{" "}
            {new Date(routine.data.published_at).toLocaleDateString()}
          </p>
          {routine.data.entries.length === 0 ? (
            <EmptyState title="No classes for this section." description="The published timetable has no classes for it." />
          ) : (
            <>
              <RoutineTable routine={routine.data} />
              <Courses routine={routine.data} />
            </>
          )}
        </>
      )}
    </>
  );
}

export default function RoutinePage() {
  return (
    <Suspense fallback={<Loading />}>
      <RoutineView />
    </Suspense>
  );
}
