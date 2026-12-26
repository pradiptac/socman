"use client";

import { useQuery } from "@tanstack/react-query";

import { useChosenBooks } from "@/features/finance/data";
import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/** The society or a club, with what the person may do for those who work there. */
export function useWorkplaces(clubId?: string | null) {
  const { me, societyId } = useCurrent();
  const chosen = useChosenBooks(societyId);
  const query = useQuery({
    queryKey: ["workplaces", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/workplaces", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const places = query.data ?? [];
  const place =
    clubId !== undefined
      ? places.find((p) => p.club_id === clubId)
      : (places.find((p) => (p.club_id ?? "society") === chosen) ?? places[0]);
  const can = (permission: string) => !!place?.can.includes(`hr.${permission}`);
  return {
    query,
    societyId,
    places,
    place,
    can,
    may: (permission: string) => can(permission) && !me.context.read_only,
    /** Also true for the supervisor of somebody, whom the API lets do this for their own people. */
    mayForTeam: (permission: string) =>
      (can(permission) || !!place?.leads) && !me.context.read_only,
  };
}

/** Everyone who works in a place, or the people of the reader when they are a supervisor. */
export function usePeople(clubId: string | null, filter: { former?: true; search?: string } = {}) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["employees", societyId, clubId, filter],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/employees", {
            params: { path: { societyId }, query: { club_id: clubId ?? undefined, ...filter } },
          }),
        )
      ).data,
  });
}
