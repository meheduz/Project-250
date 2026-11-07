"use client";

import { useState, type ReactNode } from "react";
import { errorMessage } from "../lib/api";
import { useList } from "../lib/query";
import { EmptyState } from "./(app)/dashboard/components";
import { ActionButton, RecordForm, type FieldSpec } from "./forms";
import { Button, ErrorBanner, Input, Loading, Table } from "./ui";

// Lists longer than this get a filter box.
const filterFrom = 8;

export type Column<T> = { label: string; render: (row: T) => ReactNode };

// Records lists one kind of record and, for those allowed, creates, edits and
// removes them.
export function Records<T extends { id: number | string }>({
  noun,
  path,
  listPath = path,
  columns,
  fields,
  canCreate = false,
  canEdit = false,
  removePath,
  actions,
  emptyHint = "",
  filterable = true,
  only,
}: {
  noun: string;
  path: string;
  listPath?: string;
  columns: Column<T>[];
  fields?: FieldSpec[];
  canCreate?: boolean;
  canEdit?: boolean;
  removePath?: (row: T) => string;
  actions?: (row: T) => ReactNode;
  emptyHint?: string;
  // Off where the page searches on the server instead.
  filterable?: boolean;
  // Narrows the list to the rows that concern the viewer.
  only?: (row: T) => boolean;
}) {
  const list = useList<T>(listPath);
  const [editing, setEditing] = useState<T | "new" | null>(null);
  const hasActions = canEdit || removePath || actions;
  const [filter, setFilter] = useState("");
  const plural = noun.endsWith("y") ? `${noun.slice(0, -1)}ies` : `${noun}s`;
  const needle = filter.trim().toLowerCase();
  const all = (list.data ?? []).filter((row) => !only || only(row));
  const rows = all.filter((row) => !needle || Object.values(row).some((value) => String(value ?? "").toLowerCase().includes(needle)));

  return (
    <section aria-label={`${noun} list`}>
      {canCreate && fields && editing === null ? (
        <div className="mb-4 flex justify-end">
          <Button onClick={() => setEditing("new")}>New {noun}</Button>
        </div>
      ) : null}
      {fields && editing !== null ? (
        <RecordForm
          key={editing === "new" ? "new" : editing.id}
          title={editing === "new" ? `New ${noun}` : `Edit ${noun}`}
          fields={fields}
          initial={editing === "new" ? undefined : editing}
          submit={(body) => (editing === "new" ? { path, body } : { path: `${path}/${editing.id}`, method: "PATCH", body })}
          onDone={() => setEditing(null)}
          onCancel={() => setEditing(null)}
        />
      ) : null}
      {list.isPending ? (
        <Loading />
      ) : list.error ? (
        <ErrorBanner message={errorMessage(list.error)} />
      ) : all.length === 0 ? (
        <EmptyState title={`No ${plural} yet.`} description={emptyHint} />
      ) : (
        <>
          {filterable && all.length > filterFrom ? (
            <Input type="search" aria-label={`Filter ${plural}`} placeholder={`Filter ${plural}`} className="mb-3 sm:max-w-xs" value={filter} onChange={(event) => setFilter(event.target.value)} />
          ) : null}
          {rows.length === 0 ? (
            <p className="py-6 text-sm text-slate-500">Nothing matches “{filter}”.</p>
          ) : (
        <Table head={[...columns.map((column) => column.label), ...(hasActions ? [""] : [])]}>
          {rows.map((row) => (
            <tr key={row.id} className="hover:bg-slate-50">
              {columns.map((column) => (
                <td key={column.label} className="px-5 py-4 text-slate-600">
                  {column.render(row)}
                </td>
              ))}
              {hasActions ? (
                <td className="px-5 py-4 text-right">
                  <div className="flex flex-wrap items-start justify-end gap-2">
                    {actions?.(row)}
                    {canEdit && fields ? (
                      <Button variant="secondary" onClick={() => setEditing(row)}>
                        Edit
                      </Button>
                    ) : null}
                    {removePath ? (
                      <ActionButton danger confirm={`Delete this ${noun}?`} change={{ path: removePath(row), method: "DELETE" }}>
                        Delete
                      </ActionButton>
                    ) : null}
                  </div>
                </td>
              ) : null}
            </tr>
          ))}
        </Table>
          )}
        </>
      )}
    </section>
  );
}
