import { clock } from "../../../lib/format";
import type { Routine } from "../../../lib/types";
import { Card } from "../../ui";

// RoutineTable shows a section's week as days by class times, the way
// routines are pinned on department notice boards.
export function RoutineTable({ routine }: { routine: Routine }) {
  return (
    <Card>
      <div className="overflow-x-auto" tabIndex={0} role="region" aria-label={`Weekly routine of ${routine.section.label}`}>
      <table className="min-w-full border-collapse text-sm">
        <caption className="sr-only">
          Weekly routine of {routine.section.label}, {routine.term.name}
        </caption>
        <thead>
          <tr className="bg-slate-50">
            <th scope="col" className="border-b border-r border-slate-200 px-3 py-2 text-left font-semibold text-slate-700">
              Day
            </th>
            {routine.periods.map((period) => (
              <th key={`${period.start}-${period.end}`} scope="col" className="whitespace-nowrap border-b border-r border-slate-200 px-3 py-2 text-center font-semibold tabular-nums text-slate-700">
                {clock(period.start)}–{clock(period.end)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {routine.days.map((day) => (
            <tr key={day.weekday}>
              <th scope="row" className="border-b border-r border-slate-200 bg-slate-50 px-3 py-3 text-left font-semibold text-slate-700">
                {day.name}
              </th>
              {day.cells.map((cell, index) => (
                <td key={index} className="border-b border-r border-slate-200 px-3 py-3 text-center align-top">
                  {cell.map((entry) => (
                    <div key={`${entry.offering_id}-${entry.room_code}`} className="mb-1 last:mb-0">
                      <p className="font-semibold text-slate-900" title={entry.course_title}>
                        {entry.course_code}
                      </p>
                      <p className="text-xs text-slate-600" title={entry.room_name}>
                        {entry.room_code}
                      </p>
                      <p className="text-xs text-slate-500">{entry.teacher}</p>
                    </div>
                  ))}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      </div>
    </Card>
  );
}
