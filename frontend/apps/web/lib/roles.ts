"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";

export function useRoles(enabled = true) {
  return useQuery({
    queryKey: ["roles"],
    queryFn: async () => (await call(api.GET("/iam/roles"))).data,
    enabled,
    staleTime: Infinity, // Roles change only with a new version of the application.
  });
}
