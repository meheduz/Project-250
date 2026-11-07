"use client";

import { useState } from "react";
import { errorMessage } from "../../../lib/api";
import { useList } from "../../../lib/query";
import type { Student } from "../../../lib/types";
import { ActionButton, RecordForm, type Option } from "../../forms";
import { Button, ErrorBanner, Input, Loading, Table } from "../../ui";
import { EmptyState } from "../dashboard/components";

// Students lists active student accounts and records which section each is in.
export function Students({ canEdit, sections }: { canEdit: boolean; sections: Option[] }) {
  const students = useList<Student>("/students");
  const [editing, setEditing] = useState<Student | null>(null);
  const [filter, setFilter] = useState("");

  if (students.isPending) return <Loading />;
  if (students.error) return <ErrorBanner message={errorMessage(students.error)} />;
  if (students.data.length === 0) {
    return <EmptyState title="No students yet." description="Create student accounts on the Users page, then enrol them here." />;
  }

  const section = (id: number) => sections.find((item) => item.value === id)?.label ?? "Not enrolled";
  const needle = filter.trim().toLowerCase();
  const rows = students.data.filter((row) => `${row.full_name} ${row.email} ${row.registration_no} ${section(row.section_id)}`.toLowerCase().includes(needle));

  return (
    <section aria-label="Student list">
      {editing ? (
        <RecordForm
          key={editing.id}
          title={`Enrol ${editing.full_name}`}
          fields={[
            { name: "registration_no", label: "Registration number" },
            { name: "section_id", label: "Section", type: "select", numeric: true, options: sections },
          ]}
          initial={{ registration_no: editing.registration_no, section_id: editing.section_id || undefined }}
          submit={(body) => ({ path: `/students/${editing.id}`, method: "PUT", body })}
          onDone={() => setEditing(null)}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      <Input type="search" aria-label="Filter students" placeholder="Filter by name, number or section" className="mb-3 sm:max-w-xs" value={filter} onChange={(event) => setFilter(event.target.value)} />
      <Table head={["Student", "Registration", "Section", ...(canEdit ? [""] : [])]}>
        {rows.map((row) => (
          <tr key={row.id} className="hover:bg-slate-50">
            <td className="px-5 py-4">
              <p className="font-medium text-slate-900">{row.full_name}</p>
              <p className="break-all text-xs text-slate-500">{row.email}</p>
            </td>
            <td className="px-5 py-4 tabular-nums text-slate-600">{row.registration_no || "—"}</td>
            <td className="px-5 py-4 text-slate-600">{section(row.section_id)}</td>
            {canEdit ? (
              <td className="px-5 py-4 text-right">
                <div className="flex flex-wrap items-start justify-end gap-2">
                  <Button variant="secondary" onClick={() => setEditing(row)}>
                    {row.section_id ? "Change" : "Enrol"}
                  </Button>
                  {row.section_id ? (
                    <ActionButton danger confirm={`Remove ${row.full_name} from the section?`} change={{ path: `/students/${row.id}`, method: "DELETE" }}>
                      Remove
                    </ActionButton>
                  ) : null}
                </div>
              </td>
            ) : null}
          </tr>
        ))}
      </Table>
    </section>
  );
}
