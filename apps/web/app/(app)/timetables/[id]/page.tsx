"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, api, errorMessage } from "../../../../lib/api";
import { useTermName } from "../../../../lib/query";
import { useSession } from "../../../../lib/session";
import { campusWeek, clock, minutesOf, sectionName, weekdayName } from "../../../../lib/format";
import { useList } from "../../../../lib/query";
import { approverRoles, hasRole, reviewerRoles, schedulerRoles, type Data, type Facility, type Offering, type Timetable } from "../../../../lib/types";
import { Button, Card, ErrorBanner, Field, Input, Loading, PageHeader, Select, Textarea } from "../../../ui";
import { PenaltyNote, TimetableGrid } from "../grid";
import { TimetableStatusBadge } from "../status";

function when(value?: string) {
  return value ? new Date(value).toLocaleString() : "";
}

function ReviewPanel({ timetable }: { timetable: Timetable }) {
  const session = useSession();
  const termName = useTermName();
  const queryClient = useQueryClient();
  const [rejecting, setRejecting] = useState(false);
  const [note, setNote] = useState("");

  const action = useMutation({
    mutationFn: (step: { path: "approve" | "reject" | "publish"; note?: string }) =>
      api<Data<Timetable>>(`/timetables/${timetable.id}/${step.path}`, { method: "POST", body: step.note ? { note: step.note } : {} }),
    onSuccess: (body) => {
      queryClient.setQueryData(["timetable", String(timetable.id)], body.data);
      queryClient.invalidateQueries({ queryKey: ["timetables"] });
      queryClient.invalidateQueries({ queryKey: ["published-timetable"] });
      setRejecting(false);
    },
  });

  const role = session.data?.role;
  if (!hasRole(role, approverRoles)) {
    return timetable.status === "draft" ? <p className="text-sm text-slate-500">Waiting for an admin or head of department to review it.</p> : null;
  }
  const publisher = hasRole(role, reviewerRoles);
  const ownDraft = timetable.created_by === session.data?.user_id && role !== "super_admin";

  return (
    <Card className="p-5">
      <h2 className="mb-3 text-base font-semibold text-slate-900">Review</h2>
      {action.error ? (
        <div className="mb-4">
          <ErrorBanner message={action.error instanceof ApiError && action.error.status === 409 ? "Someone else changed this timetable. Reload to see its current status." : errorMessage(action.error)} />
        </div>
      ) : null}

      {timetable.status === "draft" && !rejecting ? (
        <div className="space-y-3">
          {ownDraft ? <p className="text-sm text-slate-500">You created this draft, so someone else has to approve it. You can still reject it.</p> : null}
          <div className="flex flex-wrap gap-2">
            <Button onClick={() => action.mutate({ path: "approve" })} disabled={ownDraft || action.isPending}>
              Approve
            </Button>
            <Button variant="danger" onClick={() => setRejecting(true)} disabled={action.isPending}>
              Reject
            </Button>
          </div>
        </div>
      ) : null}

      {timetable.status === "draft" && rejecting ? (
        <form
          className="space-y-3"
          onSubmit={(event) => {
            event.preventDefault();
            if (note.trim()) action.mutate({ path: "reject", note: note.trim() });
          }}
        >
          <Field label="Why is it rejected?" htmlFor="note" hint="The note is kept with the timetable.">
            <Textarea id="note" rows={3} className="font-sans text-sm" value={note} onChange={(event) => setNote(event.target.value)} />
          </Field>
          <div className="flex gap-2">
            <Button type="submit" variant="danger" disabled={!note.trim() || action.isPending}>
              Reject timetable
            </Button>
            <Button type="button" variant="secondary" onClick={() => setRejecting(false)}>
              Cancel
            </Button>
          </div>
        </form>
      ) : null}

      {timetable.status === "approved" && !publisher ? <p className="text-sm text-slate-500">Approved. A super admin or department admin publishes it.</p> : null}
      {timetable.status === "approved" && publisher ? (
        <div className="space-y-3">
          <p className="text-sm text-slate-500">Publishing shows it to everyone and archives the timetable currently published for {termName(timetable.term_id)}, if any.</p>
          <Button
            onClick={() => {
              if (window.confirm(`Publish timetable #${timetable.id} for ${termName(timetable.term_id)}?`)) action.mutate({ path: "publish" });
            }}
            disabled={action.isPending}
          >
            Publish
          </Button>
        </div>
      ) : null}

      {timetable.status === "published" ? (
        <p className="text-sm text-slate-500">
          This is the published timetable for {termName(timetable.term_id)}.{" "}
          <Link href={`/schedule?term=${timetable.term_id}`} className="font-medium text-indigo-700 hover:underline">
            View schedule
          </Link>{" "}
          ·{" "}
          <a href={`/api/v1/exports/timetable?term_id=${timetable.term_id}`} download className="font-medium text-indigo-700 hover:underline">
            Download as CSV
          </a>{" "}
          (one row per weekly class, for your student information system)
        </p>
      ) : null}
      {timetable.status === "rejected" || timetable.status === "archived" ? <p className="text-sm text-slate-500">No further actions.</p> : null}
    </Card>
  );
}

// MovePanel lets a scheduler move one session of a draft. The API checks
// every hard rule (rooms, teachers, sections, availability, capacity) and
// recomputes the penalty score.
function MovePanel({ timetable }: { timetable: Timetable }) {
  const queryClient = useQueryClient();
  const offerings = useList<Offering>(`/offerings?term_id=${timetable.term_id}`).data ?? [];
  const rooms = useList<Facility>("/facilities").data ?? [];
  const sessions = timetable.sessions ?? [];
  const [index, setIndex] = useState(0);
  const current = sessions[index]?.slot;
  const [day, setDay] = useState<number | null>(null);
  const [from, setFrom] = useState("");
  const [until, setUntil] = useState("");
  const [room, setRoom] = useState<number | null>(null);
  const move = useMutation({
    mutationFn: () =>
      api<Data<Timetable>>(`/timetables/${timetable.id}/sessions/${index}`, {
        method: "PUT",
        body: {
          weekday: day ?? current?.weekday,
          start: from ? minutesOf(from) : current?.start,
          end: until ? minutesOf(until) : current?.end,
          room_id: room ?? current?.room_id,
        },
      }),
    onSuccess: (body) => {
      queryClient.setQueryData(["timetable", String(timetable.id)], body.data);
      setDay(null);
      setFrom("");
      setUntil("");
      setRoom(null);
    },
  });
  if (!current) return null;
  const label = (i: number) => {
    const item = sessions[i];
    const offering = offerings.find((o) => o.id === item.offering_id);
    const name = offering ? `${offering.course_code} · ${sectionName(offering)}` : `Offering ${item.offering_id}`;
    return `${name} · ${weekdayName(item.slot.weekday)} ${clock(item.slot.start)}`;
  };
  return (
    <Card className="mt-6 p-5">
      <h2 className="mb-3 text-base font-semibold text-slate-900">Move a session</h2>
      {move.error ? (
        <div className="mb-3">
          <ErrorBanner message={errorMessage(move.error)} />
        </div>
      ) : null}
      <form
        className="space-y-3"
        onSubmit={(event) => {
          event.preventDefault();
          move.mutate();
        }}
      >
        <Field label="Session" htmlFor="move-session">
          <Select id="move-session" value={index} onChange={(event) => setIndex(Number(event.target.value))}>
            {sessions.map((_, i) => (
              <option key={i} value={i}>
                {label(i)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Day" htmlFor="move-day">
          <Select id="move-day" value={day ?? current.weekday} onChange={(event) => setDay(Number(event.target.value))}>
            {campusWeek.map((d) => (
              <option key={d} value={d}>
                {weekdayName(d)}
              </option>
            ))}
          </Select>
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="From" htmlFor="move-from">
            <Input id="move-from" type="time" value={from || clock(current.start)} onChange={(event) => setFrom(event.target.value)} />
          </Field>
          <Field label="Until" htmlFor="move-until">
            <Input id="move-until" type="time" value={until || clock(current.end)} onChange={(event) => setUntil(event.target.value)} />
          </Field>
        </div>
        <Field label="Room" htmlFor="move-room">
          <Select id="move-room" value={room ?? current.room_id} onChange={(event) => setRoom(Number(event.target.value))}>
            {rooms.map((r) => (
              <option key={r.id} value={r.id}>
                {r.code} · {r.name} ({r.capacity})
              </option>
            ))}
          </Select>
        </Field>
        <Button type="submit" disabled={move.isPending}>
          Move session
        </Button>
      </form>
    </Card>
  );
}

export default function TimetablePage() {
  const { id } = useParams<{ id: string }>();
  const termName = useTermName();
  const role = useSession().data?.role;
  const timetable = useQuery({
    queryKey: ["timetable", id],
    queryFn: () => api<Data<Timetable>>(`/timetables/${id}`).then((b) => b.data),
  });

  const back = (
    <Link href="/timetables" className="text-sm font-medium text-indigo-700 hover:underline">
      ← Timetables
    </Link>
  );

  if (timetable.isPending) return <Loading />;
  if (timetable.error) {
    return (
      <>
        {back}
        <PageHeader title={`Timetable #${id}`} />
        <ErrorBanner message={timetable.error instanceof ApiError && timetable.error.status === 404 ? "This timetable does not exist." : errorMessage(timetable.error)} />
      </>
    );
  }

  const data = timetable.data;
  const history = [
    { label: "Created", at: data.created_at },
    { label: data.status === "rejected" ? "Rejected" : "Approved", at: data.reviewed_at },
    { label: "Published", at: data.published_at },
  ].filter((item) => item.at);

  return (
    <>
      {back}
      <PageHeader
        eyebrow={`${termName(data.term_id)} · from job #${data.job_id}`}
        title={`Timetable #${data.id}`}
        description={history.map((item) => `${item.label} ${when(item.at)}`).join(" · ")}
        action={<TimetableStatusBadge status={data.status} />}
      />
      {data.review_note ? (
        <div className="mb-6 rounded-lg border border-slate-200 bg-white px-4 py-3 text-sm text-slate-700">
          <span className="font-medium">Review note:</span> {data.review_note}
        </div>
      ) : null}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <section aria-labelledby="sessions-heading">
          <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
            <h2 id="sessions-heading" className="text-lg font-semibold text-slate-900">
              {data.session_count} sessions
            </h2>
            <PenaltyNote score={data.score} />
          </div>
          <TimetableGrid sessions={data.sessions ?? []} termId={data.term_id} />
        </section>
        <aside>
          <ReviewPanel timetable={data} />
          {data.status === "draft" && hasRole(role, schedulerRoles) ? <MovePanel timetable={data} /> : null}
        </aside>
      </div>
    </>
  );
}
