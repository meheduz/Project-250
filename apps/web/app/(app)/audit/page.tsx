"use client";

import { useState } from "react";
import { dateTime, describeChange } from "../../../lib/format";
import { useList } from "../../../lib/query";
import type { AuditEntry } from "../../../lib/types";
import { Records } from "../../resource";
import { Button, Input, PageHeader } from "../../ui";
import { RequireRole } from "../require-role";

const pageSize = 50;

function Audit() {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const path = `/audit?limit=${pageSize}&offset=${page * pageSize}&q=${encodeURIComponent(search)}`;
  // Shares its cache entry with the table below.
  const full = useList<AuditEntry>(path).data?.length === pageSize;
  return (
    <>
      <PageHeader eyebrow="Administration" title="Audit log" description="Every successful change. Request contents are not kept." />
      <div className="mb-4 sm:w-80">
        <label htmlFor="audit-search" className="sr-only">
          Search the log
        </label>
        <Input
          id="audit-search"
          type="search"
          placeholder="Search person or path"
          value={search}
          onChange={(event) => {
            setSearch(event.target.value);
            setPage(0);
          }}
        />
      </div>
      <Records<AuditEntry>
        key={path}
        filterable={false}
        noun="entry"
        path={path}
        columns={[
          { label: "When", render: (row) => dateTime(row.created_at) },
          { label: "Who", render: (row) => row.actor_name ?? "—" },
          {
            label: "Action",
            render: (row) => (
              <>
                <p className="text-slate-900">{describeChange(row.method, row.route)}</p>
                <code className="text-xs text-slate-400">{row.path.replace(/^\/api\/v1/, "")}</code>
              </>
            ),
          },
        ]}
      />
      <div className="mt-4 flex justify-end gap-2">
        <Button variant="secondary" disabled={page === 0} onClick={() => setPage(page - 1)}>
          Newer
        </Button>
        <Button variant="secondary" disabled={!full} onClick={() => setPage(page + 1)}>
          Older
        </Button>
      </div>
    </>
  );
}

export default function AuditPage() {
  return (
    <RequireRole roles={["super_admin"]}>
      <Audit />
    </RequireRole>
  );
}
