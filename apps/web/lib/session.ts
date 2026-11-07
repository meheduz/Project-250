"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "./api";
import type { Data, Session } from "./types";

export function useSession() {
  return useQuery({
    queryKey: ["session"],
    queryFn: () => api<Data<Session>>("/api/session").then((body) => body.data),
    staleTime: 5 * 60 * 1000,
    retry: false,
  });
}
