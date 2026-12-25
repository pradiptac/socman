"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/** The list is for staff. Residents only see their own units. */
export function useBuildings(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["buildings", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/buildings", { params: { path: { societyId } } })))
        .data,
    enabled,
  });
}
