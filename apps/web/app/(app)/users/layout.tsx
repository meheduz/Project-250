import type { ReactNode } from "react";
import { userAdminRoles } from "../../../lib/types";
import { RequireRole } from "../require-role";

export default function UsersLayout({ children }: { children: ReactNode }) {
  return <RequireRole roles={userAdminRoles}>{children}</RequireRole>;
}
