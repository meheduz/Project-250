import type { Metadata } from "next";
import type { ReactNode } from "react";
import "./globals.css";

export const metadata: Metadata = {
  title: "CampusFlow",
  description: "Academic scheduling and campus operations",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body className="bg-slate-50 font-sans text-slate-900">
        <div className="flex min-h-screen">
          <aside className="hidden w-60 shrink-0 flex-col border-r border-slate-200 bg-white lg:flex">
            <div className="flex h-16 items-center gap-2.5 border-b border-slate-200 px-6">
              <span className="grid size-8 place-items-center rounded-lg bg-indigo-600 text-sm font-bold text-white">CF</span>
              <span className="text-base font-semibold tracking-tight">CampusFlow</span>
            </div>
            <nav className="flex-1 p-3">
              <a href="/dashboard" className="block rounded-lg bg-indigo-50 px-3 py-2 text-sm font-medium text-indigo-700">
                Dashboard
              </a>
            </nav>
          </aside>
          <div className="flex min-w-0 flex-1 flex-col">
            <header className="flex h-16 items-center justify-between border-b lg:hidden border-slate-200 bg-white px-4 sm:px-8">
              <div className="flex items-center gap-2.5">
                <span className="grid size-8 place-items-center rounded-lg bg-indigo-600 text-sm font-bold text-white">CF</span>
                <span className="font-semibold">CampusFlow</span>
              </div>
            </header>
            {children}
          </div>
        </div>
      </body>
    </html>
  );
}
