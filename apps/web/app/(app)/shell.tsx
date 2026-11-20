"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState, type ReactNode } from "react";
import { api } from "../../lib/api";
import { useSession } from "../../lib/session";
import { hasRole, importRoles, reportRoles, roleLabels, schedulerRoles, teachingRoles, userAdminRoles, type Data, type Role } from "../../lib/types";

type NavItem = { href: string; label: string; roles?: Role[] };

const navGroups: { title?: string; items: NavItem[] }[] = [
  {
    items: [
      { href: "/dashboard", label: "Dashboard" },
      { href: "/notifications", label: "Notifications" },
    ],
  },
  {
    title: "Teaching",
    items: [
      { href: "/schedule", label: "Schedule" },
      { href: "/routine", label: "Weekly routine" },
      { href: "/exams", label: "Exams" },
      { href: "/timetables", label: "Timetables", roles: schedulerRoles },
      { href: "/availability", label: "Availability", roles: teachingRoles },
      { href: "/academics", label: "Academics" },
    ],
  },
  {
    title: "Campus",
    items: [
      { href: "/rooms", label: "Rooms" },
      { href: "/equipment", label: "Equipment" },
      { href: "/maintenance", label: "Maintenance" },
    ],
  },
  {
    title: "Administration",
    items: [
      { href: "/reports", label: "Reports", roles: reportRoles },
      { href: "/users", label: "Users", roles: userAdminRoles },
      { href: "/imports", label: "Import data", roles: importRoles },
      { href: "/audit", label: "Audit log", roles: ["super_admin"] },
    ],
  },
];

function Logo() {
  return (
    <span className="flex items-center gap-2.5">
      <span className="grid size-8 place-items-center rounded-xl bg-brand text-sm font-extrabold text-slate-900">CF</span>
      <span className="text-base font-extrabold tracking-tight">CampusFlow</span>
    </span>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const queryClient = useQueryClient();
  const session = useSession();
  const [menuOpen, setMenuOpen] = useState(false);
  const [signingOut, setSigningOut] = useState(false);

  const unread = useQuery({
    queryKey: ["unread"],
    queryFn: () => api<Data<{ unread: number }>>("/notifications/unread-count").then((b) => b.data.unread),
    refetchInterval: 60_000,
    retry: false,
  });
  const role = session.data?.role;
  const groups = navGroups
    .map((group) => ({ ...group, items: group.items.filter((item) => !item.roles || hasRole(role, item.roles)) }))
    .filter((group) => group.items.length > 0);

  async function signOut() {
    setSigningOut(true);
    await api("/api/session", { method: "DELETE" }).catch(() => undefined);
    queryClient.clear();
    router.replace("/login");
  }

  const link = (item: NavItem) => {
    const active = pathname === item.href || pathname.startsWith(item.href + "/");
    return (
      <Link
        key={item.href}
        href={item.href}
        aria-current={active ? "page" : undefined}
        onClick={() => setMenuOpen(false)}
        className={`flex items-center justify-between rounded-full px-3.5 py-1.5 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-indigo-600 ${active ? "bg-indigo-50 text-indigo-700" : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"}`}
      >
        {item.label}
        {item.href === "/notifications" && unread.data ? (
          <span className="rounded-full bg-indigo-600 px-1.5 text-xs font-bold leading-5 text-white" aria-label={`${unread.data} unread`}>
            {unread.data}
          </span>
        ) : null}
      </Link>
    );
  };

  const nav = (
    <nav aria-label="Main" className="flex flex-col gap-4">
      {groups.map((group) => (
        <div key={group.title ?? "top"} className="flex flex-col gap-0.5">
          {group.title ? <p className="px-3.5 pb-1 text-xs font-extrabold text-slate-400">{group.title}</p> : null}
          {group.items.map(link)}
        </div>
      ))}
    </nav>
  );

  const account = (
    <div className="border-t border-slate-100 p-3">
      {role ? <p className="px-3 pb-1 text-xs text-slate-500">Signed in as {roleLabels[role] ?? role}</p> : null}
      {link({ href: "/account", label: "Account" })}
      <button
        onClick={signOut}
        disabled={signingOut}
        className="w-full rounded-full px-3.5 py-1.5 text-left text-sm font-semibold text-slate-600 hover:bg-slate-100 hover:text-slate-900 disabled:text-slate-400"
      >
        {signingOut ? "Signing out…" : "Sign out"}
      </button>
    </div>
  );

  return (
    <div className="flex min-h-screen">
      <a href="#content" className="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 focus:rounded-lg focus:bg-white focus:px-3 focus:py-2 focus:text-sm focus:shadow">
        Skip to content
      </a>
      <aside className="sticky top-3 m-3 mr-0 hidden h-[calc(100vh-1.5rem)] w-60 shrink-0 flex-col overflow-hidden rounded-2xl border-2 border-white bg-white/90 shadow-md lg:flex">
        <div className="flex h-16 shrink-0 items-center border-b border-slate-100 px-5">
          <Logo />
        </div>
        <div className="flex-1 overflow-y-auto p-3">{nav}</div>
        {account}
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-2 z-20 mx-2 mt-2 flex h-14 items-center justify-between rounded-full border-2 border-white bg-white/95 pl-3 pr-2 shadow-sm sm:mx-4 lg:hidden">
          <Logo />
          <button
            onClick={() => setMenuOpen((open) => !open)}
            aria-expanded={menuOpen}
            aria-controls="mobile-menu"
            className="rounded-full px-4 py-1.5 text-sm font-extrabold text-slate-700 ring-1 ring-inset ring-slate-200 hover:bg-slate-50"
          >
            {menuOpen ? "Close" : "Menu"}
          </button>
        {menuOpen ? (
          <div id="mobile-menu" className="absolute inset-x-0 top-full mt-2 max-h-[calc(100dvh-5rem)] overflow-y-auto rounded-2xl border border-slate-200 bg-white shadow-lg">
            <div className="p-3">{nav}</div>
            {account}
          </div>
        ) : null}
        </header>
        <main id="content" className="flex-1 px-4 py-8 sm:px-8">
          <div className="mx-auto max-w-7xl">{children}</div>
        </main>
      </div>
    </div>
  );
}
