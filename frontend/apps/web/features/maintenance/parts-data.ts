"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/** What is in the store of the society, or in that of a club. */
export function useParts(clubId?: string) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["spare-parts", clubId ?? societyId],
    queryFn: async () =>
      (
        await call(
          clubId
            ? api.GET("/clubs/{clubId}/spare-parts", { params: { path: { clubId } } })
            : api.GET("/societies/{societyId}/spare-parts", { params: { path: { societyId } } }),
        )
      ).data,
  });
}
