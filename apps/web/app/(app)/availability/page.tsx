"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../../lib/api";
import { campusWeek, clock, minutesOf, weekdayName } from "../../../lib/format";
import { preferenceBody, preferenceForm } from "../../../lib/preferences";
import { useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { hasRole, limitSource, schedulerRoles, teachingRoles, type AvailabilityWindow, type Data, type Preference, type Department, type Teacher, type User } from "../../../lib/types";
import { RecordForm } from "../../forms";
import { Records } from "../../resource";
import { Loading, PageHeader, Select } from "../../ui";
import { RequireRole } from "../require-role";

// DepartmentLimit lets a department admin or head of department cap the
// weekly sessions of every teacher in their department; super admins choose
// the department.
function DepartmentLimit() {
  const session = useSession().data;
  const superAdmin = session?.role === "super_admin";
  const departments = useList<Department>("/departments");
  const me = useQuery({
    queryKey: ["/users", session?.user_id],
    queryFn: () => api<Data<User>>(`/users/${session?.user_id}`).then((b) => b.data),
    enabled: !!session && !superAdmin,
  });
  const [chosen, setChosen] = useState(0);
  const id = superAdmin ? chosen || departments.data?.[0]?.id : me.data?.department_id;
  const department = departments.data?.find((item) => item.id === id);
  if (departments.isPending || (!superAdmin && me.isPending)) return null;
  if (!department) {
    return <p className="mb-6 text-sm text-slate-500">Your account has no department, so there is no department teaching limit to set.</p>;
  }
  return (
    <div className="mb-8">
      {superAdmin && departments.data && departments.data.length > 1 ? (
        <div className="mb-3 w-72">
          <label htmlFor="limit-department" className="mb-1.5 block text-sm font-medium text-slate-700">
            Department
          </label>
          <Select id="limit-department" value={department.id} onChange={(event) => setChosen(Number(event.target.value))}>
            {departments.data.map((item) => (
              <option key={item.id} value={item.id}>
                {item.code} · {item.name}
              </option>
            ))}
          </Select>
        </div>
      ) : null}
      <RecordForm
        key={`department-${department.id}-${department.max_weekly_sessions ?? ""}`}
        title={`Teaching limit for ${department.code}`}
        fields={[
          {
            name: "max_weekly_sessions",
            label: "Most sessions a week per teacher",
            type: "number",
            optional: true,
            hint: "Applies to every teacher in the department; a teacher's own limit below can only lower it. Leave empty for none (18 then applies).",
          },
        ]}
        initial={{ max_weekly_sessions: department.max_weekly_sessions ?? "" }}
        submit={(body) => ({ path: `/departments/${department.id}/workload`, method: "PUT", body: { max_weekly_sessions: body.max_weekly_sessions ?? null } })}
      />
    </div>
  );
}

// Preferences are soft: the timetable may break them, but each class outside
// them costs the timetable penalty points, so the solver avoids it when it can.
function Preferences({ user }: { user: string }) {
  const path = `/faculty/${user}/preferences`;
  const preference = useQuery({ queryKey: [path], queryFn: () => api<Data<Preference | null>>(path).then((b) => b.data) });
  if (preference.isPending) return null;
  return (
    <RecordForm
      key={`pref-${user}-${preference.data?.weight ?? 0}-${preference.data?.preferred_weekdays.join(",") ?? ""}`}
      title="Teaching preferences"
      submitLabel="Save preferences"
      fields={[
        ...campusWeek.map((day) => ({ name: `day${day}`, label: `Prefer ${weekdayName(day)}`, type: "checkbox" as const })),
        { name: "start", label: "Prefer from", type: "time", optional: true, hint: "Leave both times empty for any time of day." },
        { name: "end", label: "Prefer until", type: "time", optional: true },
        { name: "weight", label: "How much it matters (1 to 10)", type: "number" },
      ]}
      initial={preferenceForm(preference.data)}
      submit={(values) => ({ path, method: "PUT", body: preferenceBody(values) })}
    />
  );
}

function Availability() {
  const session = useSession().data;
  const scheduler = hasRole(session?.role, schedulerRoles);
  const [chosen, setChosen] = useState("");
  const teachers = useList<Teacher>("/faculty", scheduler);
  const user = chosen || (scheduler ? teachers.data?.[0]?.id : session?.user_id);
  const teacher = teachers.data?.find((item) => item.id === user);

  return (
    <>
      <PageHeader eyebrow="Teaching" title="Availability" description="Timetables only place classes inside these windows. With no windows, any time is allowed." />
      {scheduler ? <DepartmentLimit /> : null}
      {scheduler && teachers.data ? (
        <div className="mb-6 w-72">
          <label htmlFor="teacher" className="mb-1.5 block text-sm font-medium text-slate-700">
            Teacher
          </label>
          <Select id="teacher" value={user ?? ""} onChange={(event) => setChosen(event.target.value)}>
            {teachers.data.map((item) => (
              <option key={item.id} value={item.id}>
                {item.full_name}
              </option>
            ))}
          </Select>
        </div>
      ) : null}
      {!user ? (
        teachers.isPending && scheduler ? (
          <Loading />
        ) : (
          <p className="text-sm text-slate-500">There are no teachers yet.</p>
        )
      ) : (
        <>
          {teacher ? (
            <RecordForm
              key={`load-${user}`}
              title="Workload limit"
              fields={[
                {
                  name: "max_weekly_sessions",
                  label: "Most sessions a week",
                  type: "number",
                  hint: `Now ${teacher.weekly_limit} (${limitSource(teacher)}). The department's limit, if lower, still applies.`,
                },
              ]}
              initial={teacher}
              submit={(body) => ({ path: `/faculty/${user}/workload`, method: "PUT", body })}
            />
          ) : null}
          <Preferences user={user} />
          <RecordForm
            key={`add-${user}`}
            title="Add a window"
            submitLabel="Add"
            fields={[
              { name: "weekday", label: "Day", type: "select", numeric: true, options: campusWeek.map((day) => ({ value: day, label: weekdayName(day) })) },
              { name: "start", label: "From", type: "time" },
              { name: "end", label: "Until", type: "time" },
            ]}
            submit={(values) => ({
              path: `/faculty/${user}/availability`,
              body: { weekday: values.weekday, start_minute: minutesOf(String(values.start)), end_minute: minutesOf(String(values.end)) },
            })}
          />
          <Records<AvailabilityWindow>
            key={user}
            noun="window"
            path={`/faculty/${user}/availability`}
            removePath={(row) => `/faculty/${user}/availability/${row.id}`}
            columns={[
              { label: "Day", render: (row) => weekdayName(row.weekday) },
              { label: "From", render: (row) => clock(row.start_minute) },
              { label: "Until", render: (row) => clock(row.end_minute) },
            ]}
          />
        </>
      )}
    </>
  );
}

export default function AvailabilityPage() {
  return (
    <RequireRole roles={teachingRoles}>
      <Availability />
    </RequireRole>
  );
}
