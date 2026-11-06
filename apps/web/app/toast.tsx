"use client";

import { useSyncExternalStore } from "react";

// A single short confirmation shown after a change succeeds.
let current: { id: number; message: string } | null = null;
let count = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

function set(next: typeof current) {
  current = next;
  listeners.forEach((listener) => listener());
}

export function toast(message: string) {
  clearTimeout(timer);
  set({ id: ++count, message });
  timer = setTimeout(() => set(null), 4000);
}

export function Toaster() {
  const shown = useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    () => current,
    () => null,
  );
  return (
    <div role="status" className="pointer-events-none fixed inset-x-0 bottom-4 z-50 flex justify-center px-4">
      {shown ? (
        <p key={shown.id} className="rounded-full border-2 border-white bg-slate-900 px-5 py-2.5 text-sm font-medium text-white shadow-lg">
          {shown.message}
        </p>
      ) : null}
    </div>
  );
}
