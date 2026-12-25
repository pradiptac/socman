"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call, type Book } from "@/lib/api/client";
import { today } from "@/lib/format";
import { useCurrent } from "@/lib/session";

/** The books of the active society: one set, or none as long as nobody opened them. */
export function useBook() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["books", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/books", { params: { path: { societyId } } })))
        .data[0] ?? null,
  });
}

export function useAccounts(bookId: string) {
  return useQuery({
    queryKey: ["book-accounts", bookId],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/accounts", { params: { path: { bookId } } }))).data,
  });
}

export function useMoneyAccounts(bookId: string) {
  return useQuery({
    queryKey: ["money-accounts", bookId],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/money-accounts", { params: { path: { bookId } } })))
        .data,
  });
}

/** What units owe. `mine` leaves out the units of others, which the office would see as well. */
export function useDues(query: { mine?: true; unit_id?: string } = {}, enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["dues", societyId, query],
    enabled,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/dues", { params: { path: { societyId }, query } }),
        )
      ).data,
  });
}

/** The financial year of a day, or the last one there is. */
export const yearOf = (book: Book, day = today()) =>
  book.years.find((year) => year.starts_on <= day && day <= year.ends_on) ??
  book.years[book.years.length - 1];
