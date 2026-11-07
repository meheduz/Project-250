"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { dateTime, sectionName } from "../../../lib/format";
import { useEnrolment, useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import type { Exam, Loan, Notification } from "../../../lib/types";
import { Card } from "../../ui";

const shown = 5;

function Panel({ title, href, empty, items }: { title: string; href: string; empty: string; items: { id: number; primary: string; secondary: ReactNode }[] }) {
  return (
    <Card className="flex flex-col">
      <div className="flex items-baseline justify-between border-b border-slate-100 px-5 py-3">
        <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
        {/* The visible words start the accessible name (WCAG 2.5.3), so voice
            control users can say "click View all". */}
        <Link href={href} className="text-sm font-medium text-indigo-700 hover:underline">
          View all<span className="sr-only"> {title.toLowerCase()}</span>
        </Link>
      </div>
      {items.length === 0 ? (
        <p className="px-5 py-4 text-sm text-slate-500">{empty}</p>
      ) : (
        <ul className="divide-y divide-slate-100">
          {items.slice(0, shown).map((item) => (
            <li key={item.id} className="px-5 py-3">
              <p className="text-sm font-medium text-slate-900">{item.primary}</p>
              <p className="text-xs text-slate-500">{item.secondary}</p>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

// Activity shows what concerns the signed-in user next. A panel whose data
// cannot be read (the module needs PostgreSQL) is left out.
export function Activity() {
  const userId = useSession().data?.user_id;
  const exams = useList<Exam>("/exams");
  const loans = useList<Loan>("/loans");
  const enrolment = useEnrolment().data;
  const notifications = useList<Notification>("/notifications");

  const upcoming = (exams.data ?? [])
    .filter((exam) => exam.status === "published" && new Date(exam.starts_at) > new Date() && (!enrolment || exam.section_id === enrolment.section_id))
    .sort((a, b) => a.starts_at.localeCompare(b.starts_at));
  const unread = (notifications.data ?? []).filter((item) => !item.read_at);
  // Managers receive every loan, so keep to this user's own.
  const mine = (loans.data ?? []).filter((loan) => loan.borrower_id === userId && !loan.returned_at);

  return (
    <div className="mt-10 grid grid-cols-1 items-start gap-4 lg:grid-cols-3">
      {exams.data ? (
        <Panel
          title="Upcoming exams"
          href="/exams"
          empty="No published exams ahead."
          items={upcoming.map((exam) => ({ id: exam.id, primary: `${exam.course_code} · ${sectionName(exam)}`, secondary: `${dateTime(exam.starts_at)} · ${exam.room_name}` }))}
        />
      ) : null}
      {notifications.data ? (
        <Panel title="Unread notifications" href="/notifications" empty="You are up to date." items={unread.map((item) => ({ id: item.id, primary: item.title, secondary: item.message }))} />
      ) : null}
      {loans.data ? (
        <Panel
          title="Equipment you have"
          href="/equipment"
          empty="Nothing is checked out to you."
          items={mine.map((loan) => ({ id: loan.id, primary: loan.name, secondary: `${new Date(loan.due_at) < new Date() ? "Overdue since" : "Due"} ${dateTime(loan.due_at)}` }))}
        />
      ) : null}
    </div>
  );
}
