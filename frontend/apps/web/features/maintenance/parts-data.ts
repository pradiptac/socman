"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

export function useParts() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["spare-parts", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/spare-parts", { params: { path: { societyId } } }),
        )
      ).data,
  });
}
