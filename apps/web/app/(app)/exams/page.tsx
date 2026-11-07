"use client";

import { useState } from "react";
import { dateTime, label, sectionName } from "../../../lib/format";
import { useEnrolment, useList, useTermName } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { hasRole, reviewerRoles, schedulerRoles, type Exam, type Facility, type Offering } from "../../../lib/types";
import { ActionButton, RecordForm } from "../../forms";
import { Records } from "../../resource";
import { Badge, Button, PageHeader } from "../../ui";

const tones = { draft: "amber", published: "green", cancelled: "gray" } as const;

export default function ExamsPage() {
  const role = useSession().data?.role;
  const scheduler = hasRole(role, schedulerRoles);
  const admin = hasRole(role, reviewerRoles);
  const termName = useTermName();
  const enrolment = useEnrolment().data;
  const [everySection, setEverySection] = useState(false);
  const mine = enrolment && !everySection ? enrolment.section_id : undefined;
  const [scheduling, setScheduling] = useState(false);
  const offerings = useList<Offering>("/offerings", scheduler).data ?? [];
  const rooms = useList<Facility>("/facilities", scheduler).data ?? [];

  return (
    <>
      <PageHeader
        eyebrow="Assessment"
        title="Exams"
        description={scheduler ? "Scheduling an exam books its room. Students see it once it is published." : "Published examinations."}
        action={scheduler && !scheduling ? <Button onClick={() => setScheduling(true)}>Schedule exam</Button> : null}
      />
      {scheduling ? (
        <RecordForm
          title="Schedule exam"
          fields={[
            {
              name: "offering_id",
              label: "Course and section",
              type: "select",
              numeric: true,
              options: offerings.map((item) => ({ value: item.id, label: `${item.course_code} · ${sectionName(item)} · ${termName(item.term_id)}` })),
            },
            {
              name: "facility_id",
              label: "Room",
              type: "select",
              numeric: true,
              options: rooms.filter((room) => room.is_active).map((room) => ({ value: room.id, label: `${room.name} (${room.capacity} seats)` })),
            },
            { name: "starts_at", label: "Starts", type: "datetime-local" },
            { name: "ends_at", label: "Ends", type: "datetime-local" },
          ]}
          submit={(body) => ({ path: "/exams", body })}
          onDone={() => setScheduling(false)}
          onCancel={() => setScheduling(false)}
        />
      ) : null}
      {enrolment ? (
        <label className="mb-4 flex items-center gap-2 text-sm text-slate-700">
          <input type="checkbox" className="size-4 rounded border-slate-300" checked={everySection} onChange={(event) => setEverySection(event.target.checked)} />
          Show every section’s exams
        </label>
      ) : null}
      <Records<Exam>
        noun="exam"
        path="/exams"
        only={mine ? (row) => row.section_id === mine : undefined}
        columns={[
          { label: "Course", render: (row) => `${row.course_code} — ${row.course_title}` },
          { label: "Section", render: sectionName },
          { label: "Room", render: (row) => row.room_name },
          { label: "Starts", render: (row) => dateTime(row.starts_at) },
          { label: "Ends", render: (row) => dateTime(row.ends_at) },
          { label: "Status", render: (row) => <Badge tone={tones[row.status]}>{label(row.status)}</Badge> },
        ]}
        actions={
          scheduler
            ? (row) => (
                <>
                  {admin && row.status === "draft" ? <ActionButton change={{ path: `/exams/${row.id}/publish` }}>Publish</ActionButton> : null}
                  {row.status === "draft" || (admin && row.status === "published") ? (
                    <ActionButton danger confirm="Cancel this exam and free its room?" change={{ path: `/exams/${row.id}/cancel` }}>
                      Cancel
                    </ActionButton>
                  ) : null}
                </>
              )
            : undefined
        }
      />
    </>
  );
}
