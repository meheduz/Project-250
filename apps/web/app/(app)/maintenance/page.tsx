"use client";

import { useState } from "react";
import { dateTime, label } from "../../../lib/format";
import { useList } from "../../../lib/query";
import { useSession } from "../../../lib/session";
import { facilityManagerRoles, hasRole, type Facility, type MaintenanceRequest } from "../../../lib/types";
import { ActionButton, RecordForm } from "../../forms";
import { Records } from "../../resource";
import { Badge, Button, PageHeader } from "../../ui";

const tones = { open: "amber", assigned: "blue", in_progress: "blue", resolved: "green", closed: "gray" } as const;
const priorities = { low: "gray", normal: "blue", high: "amber", critical: "red" } as const;

export default function MaintenancePage() {
  const session = useSession().data;
  const manager = hasRole(session?.role, facilityManagerRoles);
  const [reporting, setReporting] = useState(false);
  const [step, setStep] = useState<{ id: number; kind: "assign" | "resolve" } | null>(null);
  const rooms = useList<Facility>("/facilities").data ?? [];

  return (
    <>
      <PageHeader
        eyebrow="Facilities"
        title="Maintenance"
        description={manager ? "Every reported problem." : "Problems you reported or are assigned to."}
        action={!reporting ? <Button onClick={() => setReporting(true)}>Report a problem</Button> : null}
      />
      {reporting ? (
        <RecordForm
          title="Report a problem"
          submitLabel="Send"
          fields={[
            { name: "facility_id", label: "Room", type: "select", numeric: true, options: rooms.map((room) => ({ value: room.id, label: room.name })) },
            { name: "priority", label: "Priority", type: "select", options: ["low", "normal", "high", "critical"].map((value) => ({ value, label: label(value) })) },
            { name: "title", label: "Title" },
            { name: "description", label: "What is wrong", type: "textarea" },
          ]}
          submit={(body) => ({ path: "/maintenance", body })}
          onDone={() => setReporting(false)}
          onCancel={() => setReporting(false)}
        />
      ) : null}
      {step ? (
        <RecordForm
          key={`${step.kind}-${step.id}`}
          title={step.kind === "assign" ? `Assign request #${step.id}` : `Resolve request #${step.id}`}
          submitLabel={step.kind === "assign" ? "Assign" : "Resolve"}
          fields={[step.kind === "assign" ? { name: "assignee_email", label: "Assignee's email", type: "email" } : { name: "resolution", label: "How it was resolved", type: "textarea" }]}
          submit={(body) => ({ path: `/maintenance/${step.id}/${step.kind}`, body })}
          onDone={() => setStep(null)}
          onCancel={() => setStep(null)}
        />
      ) : null}
      <Records<MaintenanceRequest>
        noun="request"
        path="/maintenance"
        columns={[
          {
            label: "Request",
            render: (row) => (
              <div className="max-w-sm">
                <p className="font-medium text-slate-900">
                  #{row.id} {row.title}
                </p>
                <p className="text-xs">{row.description}</p>
                {row.resolution ? <p className="text-xs text-emerald-700">Resolved: {row.resolution}</p> : null}
              </div>
            ),
          },
          { label: "Room", render: (row) => row.room_name },
          { label: "Priority", render: (row) => <Badge tone={priorities[row.priority as keyof typeof priorities] ?? "gray"}>{label(row.priority)}</Badge> },
          { label: "Status", render: (row) => <Badge tone={tones[row.status]}>{label(row.status)}</Badge> },
          { label: "People", render: (row) => `${row.reporter_name} → ${row.assignee_name ?? "unassigned"}` },
          { label: "Reported", render: (row) => dateTime(row.created_at) },
        ]}
        actions={(row) => {
          const mayWork = manager || row.assignee_id === session?.user_id;
          return (
            <>
              {manager && (row.status === "open" || row.status === "assigned") ? (
                <Button variant="secondary" onClick={() => setStep({ id: row.id, kind: "assign" })}>
                  Assign
                </Button>
              ) : null}
              {mayWork && row.status === "assigned" ? <ActionButton change={{ path: `/maintenance/${row.id}/start` }}>Start</ActionButton> : null}
              {mayWork && (row.status === "assigned" || row.status === "in_progress") ? (
                <Button variant="secondary" onClick={() => setStep({ id: row.id, kind: "resolve" })}>
                  Resolve
                </Button>
              ) : null}
              {manager && row.status === "resolved" ? <ActionButton change={{ path: `/maintenance/${row.id}/close` }}>Close</ActionButton> : null}
            </>
          );
        }}
      />
    </>
  );
}
