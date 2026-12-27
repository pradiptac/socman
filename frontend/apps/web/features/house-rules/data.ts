"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

export function useHouseRules(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["house-rules", societyId],
    enabled,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/house-rules", { params: { path: { societyId } } }),
        )
      ).data,
  });
}

export function useBlocked(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["blocked-people", societyId],
    enabled,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/blocked-people", { params: { path: { societyId } } }),
        )
      ).data.items,
  });
}
