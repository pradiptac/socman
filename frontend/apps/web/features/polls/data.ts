"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/** The polls that the reader can see, or only those of one group. */
export function usePolls(groupId?: string) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["polls", societyId, groupId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/polls", {
            params: { path: { societyId }, query: { group_id: groupId } },
          }),
        )
      ).data,
  });
}
