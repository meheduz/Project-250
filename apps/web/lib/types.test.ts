import { bookingNeedsApproval, hasRole, limitSource, manageableRoles, schedulerRoles, userAdminRoles } from "./types";

describe("hasRole", () => {
  it("allows listed roles only", () => {
    expect(hasRole("hod", userAdminRoles)).toBe(true);
    expect(hasRole("faculty", userAdminRoles)).toBe(false);
    expect(hasRole(undefined, schedulerRoles)).toBe(false);
  });
});

describe("manageableRoles", () => {
  it("never lets a role below super admin hand out admin roles", () => {
    expect(manageableRoles("super_admin")).toContain("super_admin");
    expect(manageableRoles("department_admin")).not.toContain("super_admin");
    expect(manageableRoles("department_admin")).not.toContain("department_admin");
    expect(manageableRoles("hod")).toEqual(["faculty", "student"]);
    expect(manageableRoles("student")).toEqual([]);
  });
});

describe("bookingNeedsApproval", () => {
  it("holds students' bookings for approval and lets staff book directly", () => {
    expect(bookingNeedsApproval("student")).toBe(true);
    for (const role of ["faculty", "hod", "department_admin", "facility_manager", "super_admin"]) {
      expect(bookingNeedsApproval(role)).toBe(false);
    }
    expect(bookingNeedsApproval(undefined)).toBe(false);
  });
});

describe("limitSource", () => {
  const row = (own: number | null, department: number | null, limit: number) => ({ max_weekly_sessions: own, department_max_weekly_sessions: department, weekly_limit: limit });
  it("names where a teacher's weekly limit comes from", () => {
    expect(limitSource(row(null, null, 18))).toBe("default");
    expect(limitSource(row(9, 4, 4))).toBe("department");
    expect(limitSource(row(null, 4, 4))).toBe("department");
    expect(limitSource(row(2, 4, 2))).toBe("own");
    expect(limitSource(row(12, null, 12))).toBe("own");
  });
});
