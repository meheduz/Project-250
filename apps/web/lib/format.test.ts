import { clock, minutesOf, slotTime, weekdayName, describeChange } from "./format";

describe("format", () => {
  it("converts between times and minutes", () => {
    expect(clock(545)).toBe("09:05");
    expect(minutesOf("09:05")).toBe(545);
  });
  it("shows clock times only for minute values", () => {
    expect(slotTime(540, 600)).toBe("09:00–10:00");
    expect(slotTime(9, 10)).toBe("9–10");
    expect(weekdayName(1)).toBe("Monday");
  });
});

describe("describeChange", () => {
  it("words routes and leaves unknown ones as they are", () => {
    expect(describeChange("POST", "/api/v1/departments")).toBe("Created department");
    expect(describeChange("POST", "/api/v1/exams/:id/publish")).toBe("Published exam");
    expect(describeChange("DELETE", "/api/v1/faculty/:user/availability/:id")).toBe("Deleted availability window");
    expect(describeChange("POST", "/api/v1/auth/password")).toBe("Changed their password");
    expect(describeChange("POST", "/api/v1/unknown")).toBe("POST /api/v1/unknown");
  });
});
