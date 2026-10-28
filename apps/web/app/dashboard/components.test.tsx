import { render, screen } from "@testing-library/react";
import { DashboardHeader, MetricCard, ScheduleTable, StatusBadge } from "./components";

describe("dashboard components", () => {
  it("renders a metric card", () => { render(<MetricCard metric={{ label: "Rooms", value: "12", detail: "Available", trend: "up" }} />); expect(screen.getByText("Rooms")).toBeInTheDocument(); expect(screen.getByText("12")).toBeInTheDocument(); });
  it("renders the dashboard greeting", () => { render(<DashboardHeader name="Admin" />); expect(screen.getByText("Good morning, Admin")).toBeInTheDocument(); expect(screen.getByText("Generate timetable")).toBeInTheDocument(); });
  it("renders an empty schedule state", () => { render(<ScheduleTable items={[]} />); expect(screen.getByText("No scheduled classes found.")).toBeInTheDocument(); });
  it("renders a schedule row", () => { render(<ScheduleTable items={[{ id: "1", course: "Algorithms", section: "A", faculty: "Faculty", room: "A-1", day: "Monday", start: "09:00", end: "10:00", status: "published" }]} />); expect(screen.getByText("Algorithms")).toBeInTheDocument(); expect(screen.getByText("published")).toBeInTheDocument(); });
  it("renders status variants", () => { const { rerender } = render(<StatusBadge status="draft" />); expect(screen.getByText("draft")).toBeInTheDocument(); rerender(<StatusBadge status="conflict" />); expect(screen.getByText("conflict")).toBeInTheDocument(); });
});
