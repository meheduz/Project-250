import { bookingNeedsApproval, hasRole, manageableRoles, schedulerRoles, userAdminRoles } from "./types";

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
