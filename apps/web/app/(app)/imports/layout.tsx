import type { ReactNode } from "react";
import { importRoles } from "../../../lib/types";
import { RequireRole } from "../require-role";

export default function ImportsLayout({ children }: { children: ReactNode }) {
  return <RequireRole roles={importRoles}>{children}</RequireRole>;
}
