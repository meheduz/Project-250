"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { api, errorMessage } from "../../../../../lib/api";
import { campusWeek, minutesOf, weekdayName } from "../../../../../lib/format";
import { useList } from "../../../../../lib/query";
import type { Data, ScheduleJob, Term } from "../../../../../lib/types";
import { Button, Card, ErrorBanner, Field, Input, PageHeader, Select, Textarea } from "../../../../ui";

const int = z.number().int();
const slot = z.object({ weekday: int, start: int, end: int, room_id: int });

// The same shape the API accepts. The API checks it again, along with the rules
// that need the whole request (duplicate ids, sizes, time ranges).
const requestSchema = z.object({
  offerings: z
    .array(
      z.object({
        id: int,
        faculty_id: z.string().min(1),
        section_id: int,
        required_slots: int.min(1),
        students: int.optional(),
        needs_lab: z.boolean().optional(),
      }),
    )
    .min(1),
  slots: z.array(slot).min(1),
  rooms: z.array(z.object({ id: int, capacity: int, laboratory: z.boolean().optional() })).optional(),
  unavailable: z.array(z.object({ faculty_id: z.string().min(1), weekday: int, start: int, end: int })).optional(),
});

const formSchema = z
  .object({
    term_id: z.number({ message: "Enter a term number." }).int().min(1, "Must be at least 1."),
    request: z.string().min(1, "Paste the timetable data."),
  })
  .superRefine((values, ctx) => {
    let parsed: unknown;
    try {
      parsed = JSON.parse(values.request);
    } catch {
      ctx.addIssue({ code: "custom", path: ["request"], message: "This is not valid JSON." });
      return;
    }
    const result = requestSchema.safeParse(parsed);
    if (!result.success) {
      const issue = result.error.issues[0];
      ctx.addIssue({ code: "custom", path: ["request"], message: `${issue.path.join(".") || "data"}: ${issue.message}` });
    }
  });
type Values = z.infer<typeof formSchema>;

const format = `{
  "offerings":  [{ "id", "faculty_id", "section_id", "required_slots", "students"?, "needs_lab"? }],
  "slots":      [{ "weekday", "start", "end", "room_id" }],
  "rooms":      [{ "id", "capacity", "laboratory"? }],            (optional)
  "unavailable":[{ "faculty_id", "weekday", "start", "end" }]      (optional)
}`;

function JsonForm() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(formSchema) });
  const queue = useMutation({
    mutationFn: (values: Values) =>
      api<Data<ScheduleJob>>("/schedules/jobs", { method: "POST", body: { term_id: values.term_id, ...JSON.parse(values.request) } }),
    onSuccess: (body) => {
      queryClient.invalidateQueries({ queryKey: ["schedule-jobs"] });
      router.push(`/timetables/jobs/${body.data.id}`);
    },
  });

  return (
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <Card className="p-5">
          <form onSubmit={handleSubmit((values) => queue.mutate(values))} noValidate className="space-y-5">
            {queue.error ? <ErrorBanner message={errorMessage(queue.error)} /> : null}
            <div className="sm:w-48">
              <Field label="Term" htmlFor="term_id" error={errors.term_id?.message}>
                <Input id="term_id" type="number" min={1} aria-invalid={!!errors.term_id} {...register("term_id", { valueAsNumber: true })} />
              </Field>
            </div>
            <Field label="Timetable data (JSON)" htmlFor="request" error={errors.request?.message} hint="Offerings to schedule, available slots, and optionally rooms and teacher unavailability.">
              <Textarea id="request" rows={16} spellCheck={false} aria-invalid={!!errors.request} {...register("request")} />
            </Field>
            <Button type="submit" disabled={queue.isPending}>
              {queue.isPending ? "Queueing…" : "Generate timetable"}
            </Button>
          </form>
        </Card>
        <aside className="min-w-0 text-sm text-slate-600">
          <h2 className="mb-2 font-semibold text-slate-900">Format</h2>
          <pre className="whitespace-pre-wrap break-words rounded-lg bg-slate-900 p-4 text-xs leading-relaxed text-slate-100">{format}</pre>
          <ul className="mt-4 list-disc space-y-1 pl-5">
            <li>Each offering needs <code>required_slots</code> sessions, on different days.</li>
            <li>With rooms given, only rooms big enough (and labs where needed) are used.</li>
            <li>Day and time values are numbers you choose, used consistently.</li>
          </ul>
        </aside>
      </div>
  );
}

const termSchema = z.object({
  term_id: z.string().min(1, "Choose a term."),
  days: z.array(z.string()).min(1, "Choose at least one day."),
  periods: z
    .string()
    .trim()
    .regex(/^(\d{1,2}:\d{2}\s*-\s*\d{1,2}:\d{2})(\s*\n\s*\d{1,2}:\d{2}\s*-\s*\d{1,2}:\d{2})*$/, "Write one period per line, like 09:00-10:00."),
});
type TermValues = z.infer<typeof termSchema>;

// TermForm generates from the term's recorded offerings, the active rooms and
// the teachers' availability.
function TermForm() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const terms = useList<Term>("/terms");
  const {
    register,
    handleSubmit,
    setValue,
    getValues,
    formState: { errors },
  } = useForm<TermValues>({
    resolver: zodResolver(termSchema),
    // The campus teaching week, Sunday to Thursday, as a starting point.
    defaultValues: { term_id: "", days: ["7", "1", "2", "3", "4"], periods: "" },
  });
  // With a single term there is nothing to choose.
  const onlyTerm = terms.data?.length === 1 ? terms.data[0].id : undefined;
  useEffect(() => {
    if (onlyTerm !== undefined && !getValues("term_id")) setValue("term_id", String(onlyTerm));
  }, [onlyTerm, getValues, setValue]);
  const queue = useMutation({
    mutationFn: (values: TermValues) =>
      api<Data<ScheduleJob>>(`/terms/${values.term_id}/generate`, {
        method: "POST",
        body: {
          days: values.days.map(Number),
          periods: values.periods.split("\n").map((line) => {
            const [start, end] = line.split("-").map((part) => minutesOf(part.trim()));
            return { start, end };
          }),
        },
      }),
    onSuccess: (body) => {
      queryClient.invalidateQueries({ queryKey: ["schedule-jobs"] });
      router.push(`/timetables/jobs/${body.data.id}`);
    },
  });

  return (
    <Card className="max-w-2xl p-5">
      <form onSubmit={handleSubmit((values) => queue.mutate(values))} noValidate className="space-y-5">
        {queue.error ? <ErrorBanner message={errorMessage(queue.error)} /> : null}
        <Field label="Term" htmlFor="term" error={errors.term_id?.message} hint="Its course offerings are scheduled into the active rooms.">
          <Select id="term" {...register("term_id")}>
            <option value="">Choose…</option>
            {terms.data?.map((term) => (
              <option key={term.id} value={term.id}>
                {term.name}
              </option>
            ))}
          </Select>
        </Field>
        <fieldset>
          <legend className="mb-1.5 text-sm font-medium text-slate-700">Teaching days</legend>
          <div className="flex flex-wrap gap-x-4 gap-y-2">
            {campusWeek.map((day) => (
              <label key={day} className="flex items-center gap-1.5 text-sm text-slate-700">
                <input type="checkbox" value={day} className="size-4 rounded border-slate-300" {...register("days")} />
                {weekdayName(day)}
              </label>
            ))}
          </div>
          {errors.days ? (
            <p role="alert" className="mt-1 text-xs text-rose-600">
              {errors.days.message}
            </p>
          ) : null}
        </fieldset>
        <Field label="Periods" htmlFor="periods" error={errors.periods?.message} hint="One per line, like 09:00-10:00. Periods must not overlap.">
          <Textarea id="periods" rows={6} aria-invalid={!!errors.periods} {...register("periods")} />
        </Field>
        <Button type="submit" disabled={queue.isPending}>
          {queue.isPending ? "Queueing…" : "Generate timetable"}
        </Button>
      </form>
    </Card>
  );
}

export default function NewTimetablePage() {
  const [manual, setManual] = useState(false);
  return (
    <>
      <Link href="/timetables/jobs" className="text-sm font-medium text-indigo-700 hover:underline">
        ← Generation jobs
      </Link>
      <PageHeader
        eyebrow="Scheduling"
        title="New generation job"
        description="The scheduler worker places every session without double-booking rooms, teachers or sections."
        action={
          <Button variant="secondary" onClick={() => setManual((value) => !value)}>
            {manual ? "Use term data" : "Enter data as JSON"}
          </Button>
        }
      />
      {manual ? <JsonForm /> : <TermForm />}
    </>
  );
}
