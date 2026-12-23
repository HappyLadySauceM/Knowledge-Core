"use client";
import { useQuery } from "@tanstack/react-query";
import { api } from "./client";
import type { User } from "./types";

export function useSession() {
  return useQuery({
    queryKey: ["session"],
    queryFn: ({ signal }) => api<User>("/users/me", { signal }),
    staleTime: 30_000,
    refetchOnWindowFocus: "always",
    refetchOnReconnect: "always",
  });
}
