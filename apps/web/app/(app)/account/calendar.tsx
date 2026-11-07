"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage } from "../../../lib/api";
import type { CalendarFeed, Data } from "../../../lib/types";
import { toast } from "../../toast";
import { Button, Card, ErrorBanner, Input } from "../../ui";

const key = ["calendar-feed"];

function feedURL(token: string): string {
  return `${window.location.origin}/api/calendar/${token}.ics`;
}

// CalendarCard lets people subscribe to their classes, exams and bookings in
// their own calendar app. The link is shown once, right after it is created:
// only a hash is stored, so it cannot be shown again, only replaced.
export function CalendarCard() {
  const queryClient = useQueryClient();
  const [url, setURL] = useState<string | null>(null);
  const status = useQuery({ queryKey: key, queryFn: () => api<Data<CalendarFeed>>("/calendar/feed").then((body) => body.data) });
  const create = useMutation({
    mutationFn: () => api<Data<CalendarFeed>>("/calendar/feed", { method: "POST" }),
    onSuccess: (body) => {
      setURL(body.data.token ? feedURL(body.data.token) : null);
      void queryClient.invalidateQueries({ queryKey: key });
    },
  });
  const remove = useMutation({
    mutationFn: () => api("/calendar/feed", { method: "DELETE" }),
    onSuccess: () => {
      setURL(null);
      toast("Calendar link turned off.");
      void queryClient.invalidateQueries({ queryKey: key });
    },
  });
  const active = status.data?.active ?? false;
  const error = status.error ?? create.error ?? remove.error;

  async function copy() {
    if (!url) return;
    try {
      await navigator.clipboard.writeText(url);
      toast("Link copied.");
    } catch {
      toast("Select the link and copy it.");
    }
  }

  return (
    <Card className="mb-6 p-5">
      <h2 className="text-base font-semibold text-slate-900">Calendar subscription</h2>
      <p className="mt-1 text-sm text-slate-600">
        See your classes, exams and room bookings in Google Calendar, Outlook or Apple Calendar. They update automatically when a new timetable is published.
      </p>
      {error ? (
        <div className="mt-3">
          <ErrorBanner message={errorMessage(error)} />
        </div>
      ) : null}
      {url ? (
        <div className="mt-4">
          <label htmlFor="calendar-url" className="mb-1.5 block text-sm font-medium text-slate-700">
            Your private link
          </label>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input id="calendar-url" readOnly value={url} onFocus={(event) => event.currentTarget.select()} aria-describedby="calendar-url-hint" />
            <Button type="button" variant="secondary" onClick={copy}>
              Copy
            </Button>
          </div>
          <p id="calendar-url-hint" className="mt-2 text-sm text-slate-600">
            Add it in your calendar app as a subscription (&ldquo;From URL&rdquo; in Google Calendar). Anyone with the link can see these events, so keep it private. It is shown only now.
          </p>
        </div>
      ) : active ? (
        <p className="mt-3 text-sm text-slate-600">
          Your link is on
          {status.data?.last_used_at ? `, last read by a calendar app ${new Date(status.data.last_used_at).toLocaleString()}` : ", not used yet"}. If you lost it or shared it by mistake, reset it.
        </p>
      ) : null}
      <div className="mt-4 flex flex-wrap gap-2">
        <Button type="button" onClick={() => create.mutate()} disabled={create.isPending || status.isPending}>
          {active ? "Reset link" : "Create link"}
        </Button>
        {active ? (
          <Button type="button" variant="danger" onClick={() => remove.mutate()} disabled={remove.isPending}>
            Turn off
          </Button>
        ) : null}
      </div>
    </Card>
  );
}
