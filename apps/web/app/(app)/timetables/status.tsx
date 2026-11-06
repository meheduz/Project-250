import type { JobStatus, ScheduleJob, TimetableStatus } from "../../../lib/types";
import { Badge } from "../../ui";

const jobTones = { queued: "gray", running: "blue", completed: "green", failed: "red" } as const;
const jobLabels: Record<JobStatus, string> = { queued: "Queued", running: "Running", completed: "Completed", failed: "Failed" };

export function JobStatusBadge({ status }: { status: JobStatus }) {
  return <Badge tone={jobTones[status]}>{jobLabels[status]}</Badge>;
}

export function isPending(job: Pick<ScheduleJob, "status">): boolean {
  return job.status === "queued" || job.status === "running";
}

const timetableTones = { draft: "amber", approved: "blue", rejected: "red", published: "green", archived: "gray" } as const;
const timetableLabels: Record<TimetableStatus, string> = {
  draft: "Draft",
  approved: "Approved",
  rejected: "Rejected",
  published: "Published",
  archived: "Archived",
};

export function TimetableStatusBadge({ status }: { status: TimetableStatus }) {
  return <Badge tone={timetableTones[status]}>{timetableLabels[status]}</Badge>;
}
