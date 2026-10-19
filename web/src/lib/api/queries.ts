"use client";
import { useQuery } from "@tanstack/react-query";
import { api } from "./client";
import type { Organization, User } from "./types";

export function useSession() {
  return useQuery({
    queryKey: ["session"],
    queryFn: ({ signal }) => api<User>("/users/me", { signal }),
    refetchOnWindowFocus: true,
  });
}
export function useOrganization() {
  const user = useSession();
  const organizations = useQuery({
    queryKey: ["organizations", user.data?.id],
    enabled: !!user.data,
    queryFn: ({ signal }) => api<Organization[]>("/organizations", { signal }),
  });
  return { user, organizations, organization: organizations.data?.[0] };
}
