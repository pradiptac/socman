"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

export function useClubs(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["clubs", societyId],
    enabled,
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/clubs", { params: { path: { societyId } } })))
        .data,
  });
}

export function useClub(id: string | undefined) {
  return useQuery({
    queryKey: ["club", id],
    enabled: !!id,
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}", { params: { path: { clubId: id! } } }))).data,
  });
}

export function usePlans(clubId: string, enabled = true) {
  return useQuery({
    queryKey: ["club-plans", clubId],
    enabled,
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}/plans", { params: { path: { clubId } } }))).data,
  });
}

export function useFacilities(clubId: string) {
  return useQuery({
    queryKey: ["club-facilities", clubId],
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}/facilities", { params: { path: { clubId } } }))).data,
  });
}

export function useMembership(id: string | undefined) {
  return useQuery({
    queryKey: ["club-membership", id],
    enabled: !!id,
    queryFn: async () =>
      (
        await call(
          api.GET("/club-memberships/{clubMembershipId}", {
            params: { path: { clubMembershipId: id! } },
          }),
        )
      ).data,
  });
}

export function useClubEvents(clubId: string, past = false) {
  return useQuery({
    queryKey: ["club-events", clubId, past],
    queryFn: async () =>
      (
        await call(
          api.GET("/clubs/{clubId}/events", {
            params: { path: { clubId }, query: { past: past || undefined } },
          }),
        )
      ).data,
  });
}

/** Without days: everything from now on. */
export function useBookings(
  clubId: string,
  query: {
    from?: string;
    until?: string;
    membership_id?: string;
    session_id?: string;
    mine?: boolean;
    cancelled?: boolean;
  },
  enabled = true,
) {
  return useQuery({
    queryKey: ["club-bookings", clubId, query],
    enabled,
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}/bookings", { params: { path: { clubId }, query } })))
        .data,
  });
}

/** Where payments of the club go. */
export function useTills(clubId: string) {
  return useQuery({
    queryKey: ["club-tills", clubId],
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}/tills", { params: { path: { clubId } } }))).data,
  });
}

export function useMenu(facilityId: string) {
  return useQuery({
    queryKey: ["club-menu", facilityId],
    queryFn: async () =>
      (await call(api.GET("/facilities/{facilityId}/menu", { params: { path: { facilityId } } })))
        .data,
  });
}
