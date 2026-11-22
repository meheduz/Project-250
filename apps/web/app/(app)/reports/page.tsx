"use client";

import { useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { api, errorMessage } from "../../../lib/api";
import { useList } from "../../../lib/query";
import { limitSource, reportRoles, type Data, type Term } from "../../../lib/types";
import { ErrorBanner, Input, Loading, PageHeader, Select, Table } from "../../ui";
import { RequireRole } from "../require-role";

type RoomUsage = { id: number; name: string; code: string; bookings: number; booked_hours: number; utilization: number };
type Workload = {
  id: string;
  full_name: string;
  department_code: string;
  max_weekly_sessions: number | null;
  department_max_weekly_sessions: number | null;
  weekly_limit: number;
  assigned_sessions: number;
};
type EquipmentSummary = { states: { state: string; total: number }[]; overdue_loans: number };
type MaintenanceSummary = { status: string; priority: string; total: number };

function isoDate(offsetDays: number): string {
  return new Date(Date.now() + offsetDays * 86_400_000).toISOString().slice(0, 10);
}

function Report<T>({ title, head, query, rows, empty }: { title: string; head: string[]; query: { isPending: boolean; error: Error | null; data?: T[] }; rows: (item: T) => ReactNode[]; empty: string }) {
  return (
    <section className="mt-10">
      <h2 className="mb-4 text-lg font-semibold text-slate-900">{title}</h2>
      {query.error ? (
        <ErrorBanner message={errorMessage(query.error)} />
      ) : query.isPending ? (
        <Loading />
      ) : !query.data?.length ? (
        <p className="text-sm text-slate-500">{empty}</p>
      ) : (
        <Table head={head}>
          {query.data.map((item, index) => (
            <tr key={index}>
              {rows(item).map((cell, column) => (
                <td key={column} className="px-5 py-3 text-slate-600">
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </Table>
      )}
    </section>
  );
}

function Reports() {
  const [from, setFrom] = useState(isoDate(0));
  const [to, setTo] = useState(isoDate(30));
  const [hours, setHours] = useState("8");
  const [chosenTerm, setChosenTerm] = useState<number>();
  const terms = useList<Term>("/terms").data ?? [];
  const term = chosenTerm ?? terms[0]?.id;

  const rooms = useList<RoomUsage>(`/reports/rooms?from=${from}&to=${to}&hours_per_day=${hours}`);
  const workload = useList<Workload>(`/reports/workload?term_id=${term}`, term !== undefined);
  const maintenance = useList<MaintenanceSummary>("/reports/maintenance");
  const equipment = useQuery({ queryKey: ["/reports/equipment"], queryFn: () => api<Data<EquipmentSummary>>("/reports/equipment").then((b) => b.data) });

  return (
    <>
      <PageHeader eyebrow="Insight" title="Reports" description="Computed from the records as they are now." />
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:max-w-2xl">
        <label className="text-sm font-medium text-slate-700">
          From
          <Input type="date" value={from} onChange={(event) => setFrom(event.target.value)} />
        </label>
        <label className="text-sm font-medium text-slate-700">
          To
          <Input type="date" value={to} onChange={(event) => setTo(event.target.value)} />
        </label>
        <label className="text-sm font-medium text-slate-700">
          Usable hours a day
          <Input type="number" min={1} max={24} value={hours} onChange={(event) => setHours(event.target.value)} />
        </label>
      </div>
      <Report
        title="Room use"
        head={["Room", "Bookings", "Booked hours", "Utilization"]}
        query={rooms}
        empty="There are no active rooms."
        rows={(item) => [`${item.code} — ${item.name}`, item.bookings, item.booked_hours.toFixed(1), `${item.utilization.toFixed(1)}%`]}
      />
      {term === undefined ? null : (
        <>
          <div className="mt-10 w-64">
            <label htmlFor="report-term" className="mb-1.5 block text-sm font-medium text-slate-700">
              Term
            </label>
            <Select id="report-term" value={term} onChange={(event) => setChosenTerm(Number(event.target.value))}>
              {terms.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </Select>
          </div>
          <Report
            title="Teaching workload"
            head={["Teacher", "Department", "Sessions a week", "Limit", "Department limit"]}
            query={workload}
            empty="There are no teachers."
            rows={(item) => [
              item.full_name,
              item.department_code || "—",
              item.assigned_sessions > item.weekly_limit ? `${item.assigned_sessions} (over the limit)` : item.assigned_sessions,
              `${item.weekly_limit} (${limitSource(item)})`,
              item.department_max_weekly_sessions ?? "—",
            ]}
          />
        </>
      )}
      <Report
        title="Equipment"
        head={["State", "Items"]}
        query={{ isPending: equipment.isPending, error: equipment.error, data: equipment.data?.states }}
        empty="No equipment is registered."
        rows={(item) => [item.state, item.total]}
      />
      {equipment.data ? <p className="mt-2 text-sm text-slate-500">Overdue loans: {equipment.data.overdue_loans}</p> : null}
      <Report title="Maintenance" head={["Status", "Priority", "Requests"]} query={maintenance} empty="No problems have been reported." rows={(item) => [item.status.replace("_", " "), item.priority, item.total]} />
    </>
  );
}

export default function ReportsPage() {
  return (
    <RequireRole roles={reportRoles}>
      <Reports />
    </RequireRole>
  );
}
