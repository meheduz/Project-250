"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useSession } from "../../lib/session";
import { hasRole, type Role } from "../../lib/types";
import { Loading } from "../ui";

// RequireRole hides a page from roles that cannot use it. It only improves the
// experience: the API enforces the same rules on every request.
export function RequireRole({ roles, children }: { roles: Role[]; children: ReactNode }) {
  const session = useSession();
  if (session.isPending) return <Loading />;
  if (!hasRole(session.data?.role, roles)) {
    return (
      <div className="py-16 text-center">
        <p className="text-sm font-semibold text-indigo-600">403</p>
        <h1 className="mt-2 text-2xl font-semibold tracking-tight text-slate-950">You don&apos;t have access to this page</h1>
        <p className="mt-2 text-sm text-slate-500">Ask an administrator if you need it.</p>
        <Link href="/dashboard" className="mt-6 inline-block text-sm font-medium text-indigo-700 hover:underline">
          Back to dashboard
        </Link>
      </div>
    );
  }
  return <>{children}</>;
}
