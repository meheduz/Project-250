import { campusWeek, clock, minutesOf } from "./format";
import type { Preference } from "./types";

// preferenceForm turns saved preferences into form values: one checkbox per
// campus day, optional preferred hours and a weight.
export function preferenceForm(preference: Preference | null | undefined) {
  const values: Record<string, string | number | boolean> = {
    start: preference?.preferred_start != null ? clock(preference.preferred_start) : "",
    end: preference?.preferred_end != null ? clock(preference.preferred_end) : "",
    weight: preference?.weight ?? 1,
  };
  for (const day of campusWeek) values[`day${day}`] = preference?.preferred_weekdays.includes(day) ?? false;
  return values;
}

// preferenceBody turns form values into the API's request body.
export function preferenceBody(values: Record<string, string | number | boolean>) {
  const start = String(values.start ?? "");
  const end = String(values.end ?? "");
  return {
    preferred_weekdays: campusWeek.filter((day) => values[`day${day}`] === true),
    preferred_start: start ? minutesOf(start) : null,
    preferred_end: end ? minutesOf(end) : null,
    weight: Number(values.weight) || 1,
  };
}
