import { render, screen, within } from "@testing-library/react";
import type { Routine } from "../../../lib/types";
import { RoutineTable } from "./table";

const entry = { offering_id: 1, weekday: 7, start: 540, end: 600, course_code: "CSE101", course_title: "Structured Programming", teacher: "Rahim Uddin", room_code: "IICT-101", room_name: "IICT Room 101" };
const routine: Routine = {
  section: { id: 7, label: "CSE A (2025-26)", program_name: "BSc in CSE", department_name: "CSE", semester: 1 },
  term: { id: 1, name: "Semester 1, 2027" },
  published_at: "2026-12-01T09:00:00Z",
  periods: [
    { start: 540, end: 600 },
    { start: 600, end: 660 },
  ],
  days: [
    { weekday: 7, name: "Sunday", cells: [[entry], []] },
    { weekday: 1, name: "Monday", cells: [[], [{ ...entry, weekday: 1, start: 600, end: 660, room_code: "C-204" }]] },
  ],
  entries: [entry],
};

describe("RoutineTable", () => {
  it("lays classes out by day and time", () => {
    render(<RoutineTable routine={routine} />);
    expect(screen.getByRole("columnheader", { name: "09:00–10:00" })).toBeInTheDocument();
    const rows = screen.getAllByRole("row");
    expect(within(rows[1]).getByRole("rowheader")).toHaveTextContent("Sunday");
    expect(within(rows[1]).getAllByRole("cell")[0]).toHaveTextContent("CSE101IICT-101Rahim Uddin");
    expect(within(rows[1]).getAllByRole("cell")[1]).toBeEmptyDOMElement();
    expect(within(rows[2]).getAllByRole("cell")[1]).toHaveTextContent("C-204");
    expect(screen.getByText("Weekly routine of CSE A (2025-26), Semester 1, 2027")).toBeInTheDocument();
  });
});
