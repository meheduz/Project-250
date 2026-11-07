"use client";

import { useState } from "react";
import { clock, minutesOf, weekdayName, weekdays } from "../../../lib/format";
import { useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { hasRole, schedulerRoles, teachingRoles, type AvailabilityWindow, type Teacher } from "../../../lib/types";
import { RecordForm } from "../../forms";
import { Records } from "../../resource";
import { Loading, PageHeader, Select } from "../../ui";
import { RequireRole } from "../require-role";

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
              fields={[{ name: "max_weekly_sessions", label: "Most sessions a week", type: "number", hint: "18 applies while this is empty." }]}
              initial={teacher}
              submit={(body) => ({ path: `/faculty/${user}/workload`, method: "PUT", body })}
            />
          ) : null}
          <RecordForm
            key={`add-${user}`}
            title="Add a window"
            submitLabel="Add"
            fields={[
              { name: "weekday", label: "Day", type: "select", numeric: true, options: weekdays.map((label, index) => ({ value: index + 1, label })) },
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
