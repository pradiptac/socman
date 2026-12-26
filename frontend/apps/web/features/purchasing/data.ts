"use client";

import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";

import { chooseBooks, useChosenBooks } from "@/features/finance/data";
import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/**
 * For whom the person buys, and what they may do there: the society, or one of its clubs. A record names its
 * own book; otherwise it is the place that was chosen last, or the first.
 */
export function usePlaces(bookId?: string) {
  const { me, societyId } = useCurrent();
  const chosen = useChosenBooks(societyId);
  const query = useQuery({
    queryKey: ["purchasing", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/purchasing", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const places = query.data ?? [];
  const place = bookId
    ? places.find((p) => p.book_id === bookId)
    : (places.find((p) => (p.club_id ?? "society") === chosen) ?? places[0]);
  const shown = bookId && place ? (place.club_id ?? "society") : undefined;
  useEffect(() => {
    // Links from the record lead to screens of the same place.
    if (shown && shown !== chosen) chooseBooks(societyId, shown);
  }, [shown, chosen, societyId]);
  const can = (permission: string) => !!place?.can.includes(`procurement.${permission}`);
  return {
    query,
    societyId,
    places,
    place,
    can,
    /** Like `can`, for what changes something. */
    may: (permission: string) => can(permission) && !me.context.read_only,
  };
}

/** What forms offer to choose from. */
export function useOptions(bookId: string) {
  return useQuery({
    queryKey: ["purchasing-options", bookId],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/purchasing-options", { params: { path: { bookId } } })))
        .data,
  });
}

export function useVendorBills(
  bookId: string,
  query: { open?: boolean; vendor_id?: string; order_id?: string; contract_id?: string },
  enabled = true,
) {
  return useQuery({
    queryKey: ["vendor-bills", bookId, query],
    enabled,
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/vendor-bills", { params: { path: { bookId }, query } })))
        .data,
  });
}
