"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call, type Place, type PlacePause } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { useCurrent } from "@/lib/session";

/** The places that can be booked, and what the reader may do with them. */
export function usePlaces() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["places", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/places", { params: { path: { societyId } } })))
        .data,
  });
}

/** Homes that cannot book for some days: all of them for the office, and the own ones for everybody else. */
export function usePauses() {
  const { societyId, can } = useCurrent();
  return useQuery({
    queryKey: ["place-pauses", societyId],
    enabled: can("amenity.booking.view"),
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/place-pauses", { params: { path: { societyId } } }),
        )
      ).data,
  });
}

/** A pause ends at midnight, and people think of the day before. */
export const lastDayOf = (pause: PlacePause) =>
  formatDate(new Date(Date.parse(pause.ends_at) - 1000).toISOString());

/** The times of a place from a day on. */
export function useTimes(place: Place, from: string) {
  // A booking that begins on the last time of a day can go on over midnight.
  const days = Math.min(31, 1 + Math.ceil((place.slot_minutes * place.max_slots) / 1440));
  return useQuery({
    queryKey: ["place-times", place.id, from, days],
    staleTime: 0, // Others book at the same time.
    refetchInterval: 60_000,
    queryFn: async () =>
      (
        await call(
          api.GET("/places/{placeId}/availability", {
            params: { path: { placeId: place.id }, query: { from, days } },
          }),
        )
      ).data,
  });
}
