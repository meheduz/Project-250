"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, api, errorMessage } from "../../../../lib/api";
import { useTermName } from "../../../../lib/query";
import { useSession } from "../../../../lib/session";
import { hasRole, reviewerRoles, type Data, type Timetable } from "../../../../lib/types";
import { Button, Card, ErrorBanner, Field, Loading, PageHeader, Textarea } from "../../../ui";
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
  if (!hasRole(role, reviewerRoles)) {
    return timetable.status === "draft" ? <p className="text-sm text-slate-500">Waiting for a super admin or department admin to review it.</p> : null;
  }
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

      {timetable.status === "approved" ? (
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

export default function TimetablePage() {
  const { id } = useParams<{ id: string }>();
  const termName = useTermName();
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
        </aside>
      </div>
    </>
  );
}
