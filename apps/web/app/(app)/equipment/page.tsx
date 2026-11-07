"use client";

import { useState } from "react";
import { dateTime, label } from "../../../lib/format";
import { useSession } from "../../../lib/session";
import { facilityManagerRoles, hasRole, type Equipment, type Loan } from "../../../lib/types";
import { ActionButton, RecordForm } from "../../forms";
import { Records } from "../../resource";
import { Badge, Button, PageHeader } from "../../ui";

const tones = { available: "green", borrowed: "blue", maintenance: "amber", retired: "gray" } as const;

export default function EquipmentPage() {
  const manager = hasRole(useSession().data?.role, facilityManagerRoles);
  const [lending, setLending] = useState<Equipment | null>(null);

  const state = (item: Equipment, next: Equipment["state"], label: string) => (
    <ActionButton danger={next === "retired"} confirm={next === "retired" ? `Retire ${item.name}? This cannot be undone.` : undefined} change={{ path: `/equipment/${item.id}/state`, body: { state: next } }}>
      {label}
    </ActionButton>
  );

  return (
    <>
      <PageHeader eyebrow="Inventory" title="Equipment" description="What can be borrowed, and what is out." />
      {lending ? (
        <RecordForm
          key={lending.id}
          title={`Check out ${lending.name}`}
          submitLabel="Check out"
          fields={[
            { name: "borrower_email", label: "Borrower's email", type: "email" },
            { name: "due_at", label: "Due back", type: "datetime-local" },
            { name: "note", label: "Note", optional: true },
          ]}
          submit={(body) => ({ path: `/equipment/${lending.id}/checkout`, body })}
          onDone={() => setLending(null)}
          onCancel={() => setLending(null)}
        />
      ) : null}
      <Records<Equipment>
        noun="item"
        path="/equipment"
        canCreate={manager}
        fields={[
          { name: "asset_tag", label: "Asset tag" },
          { name: "name", label: "Name" },
          { name: "category", label: "Category" },
        ]}
        columns={[
          { label: "Tag", render: (row) => row.asset_tag },
          { label: "Name", render: (row) => row.name },
          { label: "Category", render: (row) => row.category },
          { label: "State", render: (row) => <Badge tone={tones[row.state]}>{label(row.state)}</Badge> },
          { label: "Borrower", render: (row) => (row.borrower_name ? `${row.borrower_name}, due ${dateTime(row.due_at ?? "")}` : "—") },
        ]}
        actions={
          manager
            ? (row) => (
                <>
                  {row.state === "available" ? (
                    <>
                      <Button variant="secondary" onClick={() => setLending(row)}>
                        Check out
                      </Button>
                      {state(row, "maintenance", "Maintenance")}
                    </>
                  ) : null}
                  {row.state === "maintenance" ? state(row, "available", "Back in service") : null}
                  {row.state === "borrowed" && row.loan_id ? <ActionButton change={{ path: `/loans/${row.loan_id}/return` }}>Return</ActionButton> : null}
                  {row.state === "available" || row.state === "maintenance" ? state(row, "retired", "Retire") : null}
                </>
              )
            : undefined
        }
      />
      <h2 className="mb-4 mt-10 text-lg font-semibold text-slate-900">{manager ? "Loan history" : "Your loans"}</h2>
      <Records<Loan>
        noun="loan"
        path="/loans"
        columns={[
          { label: "Item", render: (row) => `${row.asset_tag} — ${row.name}` },
          { label: "Borrower", render: (row) => row.borrower_name },
          { label: "Out", render: (row) => dateTime(row.checked_out_at) },
          { label: "Due", render: (row) => dateTime(row.due_at) },
          {
            label: "Returned",
            render: (row) => (row.returned_at ? dateTime(row.returned_at) : new Date(row.due_at) < new Date() ? <Badge tone="red">Overdue</Badge> : "Not yet"),
          },
        ]}
      />
    </>
  );
}
