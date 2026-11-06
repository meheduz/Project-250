"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { ApiError, api, errorMessage } from "../../../../../lib/api";
import { useTermName } from "../../../../../lib/query";
import type { Data, ScheduleJob, Timetable } from "../../../../../lib/types";
import { Button, Card, ErrorBanner, Loading, PageHeader } from "../../../../ui";
import { PenaltyNote, TimetableGrid } from "../../grid";
import { JobStatusBadge, isPending } from "../../status";

export default function TimetableJobPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const termName = useTermName();
  const queryClient = useQueryClient();
  const job = useQuery({
    queryKey: ["schedule-job", id],
    queryFn: () => api<Data<ScheduleJob>>(`/schedules/jobs/${id}`).then((b) => b.data),
    refetchInterval: (query) => (query.state.data && isPending(query.state.data) ? 2000 : false),
  });
  const createDraft = useMutation({
    mutationFn: () => api<Data<Timetable>>("/timetables", { method: "POST", body: { job_id: Number(id) } }),
    onSuccess: (body) => {
      queryClient.invalidateQueries({ queryKey: ["timetables"] });
      router.push(`/timetables/${body.data.id}`);
    },
  });

  const back = (
    <Link href="/timetables/jobs" className="text-sm font-medium text-indigo-700 hover:underline">
      ← Generation jobs
    </Link>
  );

  if (job.isPending) return <Loading />;
  if (job.error) {
    return (
      <>
        {back}
        <PageHeader title={`Job #${id}`} />
        <ErrorBanner message={job.error instanceof ApiError && job.error.status === 404 ? "This job does not exist." : errorMessage(job.error)} />
      </>
    );
  }

  const data = job.data;
  return (
    <>
      {back}
      <PageHeader
        eyebrow={termName(data.term_id)}
        title={`Job #${data.id}`}
        description={`Created ${new Date(data.created_at).toLocaleString()} · attempt ${data.attempts}`}
        action={
          <div className="flex items-center gap-3">
            <JobStatusBadge status={data.status} />
            {data.result ? (
              <Button onClick={() => createDraft.mutate()} disabled={createDraft.isPending}>
                {createDraft.isPending ? "Creating…" : "Create draft timetable"}
              </Button>
            ) : null}
          </div>
        }
      />
      {createDraft.error ? (
        <div className="mb-6">
          <ErrorBanner message={errorMessage(createDraft.error)} />
        </div>
      ) : null}

      {isPending(data) ? (
        <Card className="p-5">
          <Loading label={data.status === "queued" ? "Waiting for the scheduler worker…" : "Generating the timetable…"} />
        </Card>
      ) : null}
      {data.status === "failed" ? <ErrorBanner message={data.error ?? "The job failed."} /> : null}

      {data.result ? (
        <section aria-labelledby="result-heading">
          <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
            <h2 id="result-heading" className="text-lg font-semibold text-slate-900">
              {data.result.assignments.length} sessions placed
            </h2>
            <PenaltyNote score={data.result.score} />
          </div>
          <TimetableGrid sessions={data.result.assignments} termId={data.term_id} />
        </section>
      ) : null}
    </>
  );
}
