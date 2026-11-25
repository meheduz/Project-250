"use client";

import { sectionName, slotTime, weekOrder, weekdayName } from "../../../lib/format";
import { useList } from "../../../lib/query";
import type { Assignment, Facility, Offering } from "../../../lib/types";
import { Card } from "../../ui";

function byDay(assignments: Assignment[]): [number, Assignment[]][] {
  const days = new Map<number, Assignment[]>();
  for (const item of assignments) {
    const list = days.get(item.slot.weekday) ?? [];
    list.push(item);
    days.set(item.slot.weekday, list);
  }
  return [...days.entries()]
    .sort(([a], [b]) => weekOrder(a, b))
    .map(([day, list]) => [day, [...list].sort((a, b) => a.slot.start - b.slot.start || a.slot.room_id - b.slot.room_id)]);
}

// TimetableGrid shows sessions grouped by day, naming the offerings and rooms
// that are on record. A timetable generated from typed-in data may refer to
// ids with no record; those are shown as numbers.
export function TimetableGrid({ sessions, termId }: { sessions: Assignment[]; termId: number }) {
  const offerings = useList<Offering>(`/offerings?term_id=${termId}`).data ?? [];
  const rooms = useList<Facility>("/facilities").data ?? [];

  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
      {byDay(sessions).map(([day, list]) => (
        <Card key={day} className="overflow-hidden">
          <h3 className="border-b border-slate-200 bg-slate-50 px-4 py-2 text-sm font-semibold text-slate-700">{weekdayName(day)}</h3>
          <ul className="divide-y divide-slate-100">
            {list.map((session) => {
              const offering = offerings.find((item) => item.id === session.offering_id);
              const room = rooms.find((item) => item.id === session.slot.room_id);
              return (
                <li key={`${session.offering_id}-${session.slot.start}-${session.slot.room_id}`} className="px-4 py-2.5 text-sm">
                  <div className="flex items-baseline justify-between gap-3">
                    <span className="font-medium text-slate-900">
                      {offering ? `${offering.course_code} · ${sectionName(offering)}` : `Offering ${session.offering_id}`}
                    </span>
                    <span className="shrink-0 tabular-nums text-slate-500">{slotTime(session.slot.start, session.slot.end)}</span>
                  </div>
                  <p className="text-xs text-slate-500">
                    {offering ? `${offering.faculty_name} · ` : ""}
                    {room ? room.name : `room ${session.slot.room_id}`}
                  </p>
                </li>
              );
            })}
          </ul>
        </Card>
      ))}
    </div>
  );
}

export function PenaltyNote({ score }: { score: number }) {
  return <p className="text-sm text-slate-500">Penalty {score}: one point for each session beyond three on the same day</p>;
}
