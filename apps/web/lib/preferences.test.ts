import { describe, expect, it } from "vitest";
import { preferenceBody, preferenceForm } from "./preferences";

describe("teaching preferences", () => {
  it("round-trips saved preferences through the form", () => {
    const saved = { user_id: "u", preferred_weekdays: [7, 2], preferred_start: 540, preferred_end: 780, weight: 4 };
    const body = preferenceBody(preferenceForm(saved));
    expect(body).toEqual({ preferred_weekdays: [7, 2], preferred_start: 540, preferred_end: 780, weight: 4 });
  });

  it("sends no hours and weight 1 when nothing is set", () => {
    expect(preferenceBody(preferenceForm(null))).toEqual({ preferred_weekdays: [], preferred_start: null, preferred_end: null, weight: 1 });
  });
});
