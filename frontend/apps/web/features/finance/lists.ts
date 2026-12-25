"use client";

import { api, call } from "@/lib/api/client";
import { usePages } from "@/lib/use-pages";

type BillFilter = {
  unit_id?: string;
  mine?: true;
  search?: string;
  state?: "open" | "overdue" | "paid" | "cancelled";
};

export function useBills(bookId: string | null, filter: BillFilter = {}) {
  return usePages(
    ["bills", bookId, filter],
    (cursor) =>
      call(
        api.GET("/books/{bookId}/invoices", {
          params: { path: { bookId: bookId! }, query: { ...filter, cursor } },
        }),
      ),
    !!bookId,
  );
}

export function usePayments(
  bookId: string | null,
  filter: { unit_id?: string; mine?: true; search?: string } = {},
) {
  return usePages(
    ["payments", bookId, filter],
    (cursor) =>
      call(
        api.GET("/books/{bookId}/payments", {
          params: { path: { bookId: bookId! }, query: { ...filter, cursor } },
        }),
      ),
    !!bookId,
  );
}
