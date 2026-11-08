"use client";

import { api } from "../../../lib/api";
import { useEnrolment } from "../../../lib/query";
import { RecordForm } from "../../forms";
import { Card, PageHeader } from "../../ui";
import { CalendarCard } from "./calendar";

// A new password ends every session, this one included.
async function signInAgain() {
  await api("/api/session", { method: "DELETE" }).catch(() => undefined);
  window.location.assign("/login");
}

export default function AccountPage() {
  const enrolment = useEnrolment().data;
  const details = enrolment
    ? [
        ["Registration number", enrolment.registration_no],
        ["Department", enrolment.department_name],
        ["Program", `${enrolment.program_name} (${enrolment.program_code})`],
        ["Section", [enrolment.section_name, enrolment.session].filter(Boolean).join(" · ")],
        ["Semester", String(enrolment.semester)],
      ]
    : [];
  return (
    <>
      <PageHeader eyebrow="Account" title="Your account" description="Your details, calendar subscription and password." />
      <div className="max-w-2xl">
        {details.length > 0 ? (
          <Card className="mb-6 p-5">
            <h2 className="mb-4 text-base font-semibold text-slate-900">Your enrolment</h2>
            <dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2">
              {details.map(([term, value]) => (
                <div key={term}>
                  <dt className="text-slate-500">{term}</dt>
                  <dd className="break-words font-medium text-slate-900">{value}</dd>
                </div>
              ))}
            </dl>
          </Card>
        ) : null}
        <CalendarCard />
        <RecordForm
          title="Password"
          submitLabel="Change password"
          fields={[
            { name: "current_password", label: "Current password", type: "password" },
            { name: "new_password", label: "New password", type: "password", hint: "At least 8 characters. Afterwards you sign in again, and your other sessions are signed out." },
          ]}
          submit={(body) => ({ path: "/auth/password", body })}
          onDone={signInAgain}
        />
      </div>
    </>
  );
}
