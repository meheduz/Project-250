import type { ReactNode } from "react";
import { schedulerRoles } from "../../../lib/types";
import { RequireRole } from "../require-role";

export default function TimetablesLayout({ children }: { children: ReactNode }) {
  return <RequireRole roles={schedulerRoles}>{children}</RequireRole>;
}
