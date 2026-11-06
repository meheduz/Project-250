"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "../app/toast";
import { api } from "./api";
import type { Data, Enrolment, Term } from "./types";

// useList reads a list endpoint; the path is also the cache key.
export function useList<T>(path: string, enabled = true) {
  return useQuery({
    queryKey: [path],
    queryFn: () => api<Data<T[]>>(path).then((b) => b.data ?? []),
    enabled,
  });
}

export type Change = { path: string; method?: string; body?: unknown };

// useEnrolment is the signed-in student's enrolment, or null when none is
// recorded.
export function useEnrolment() {
  return useQuery({
    queryKey: ["/me/enrolment"],
    queryFn: () => api<Data<Enrolment | null>>("/me/enrolment").then((b) => b.data),
    retry: false,
  });
}

// useTermName names a term, falling back to its number when it has no record.
export function useTermName(): (id: number) => string {
  const terms = useList<Term>("/terms").data;
  return (id) => terms?.find((term) => term.id === id)?.name ?? `Term ${id}`;
}

// useChange sends a change and then refreshes everything on screen, so lists
// that depend on one another stay consistent.
export function useChange(onDone?: () => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ path, method = "POST", body }: Change) => api(path, { method, body }),
    onSuccess: (_, { method }) => {
      toast(method === "DELETE" ? "Deleted." : "Done.");
      queryClient.invalidateQueries();
      onDone?.();
    },
  });
}
