"use client";

import { useQueries, useQuery } from "@tanstack/react-query";
import { usePathname } from "next/navigation";
import { useEffect, useSyncExternalStore } from "react";

import { useClubs } from "@/features/clubs/data";
import { api, call, type Book, type ClubListItem } from "@/lib/api/client";
import { today } from "@/lib/format";
import { useCurrent } from "@/lib/session";

/** What somebody needs in a club to do in its books what the key allows in those of the society. */
const views = "club.accounting.view";
const manages = "club.accounting.manage";
const inClub: Record<string, string> = {
  "finance.report.view": views,
  "finance.report.export": views,
  "finance.journal.view": views,
  "finance.correction.view": views,
  "finance.journal.create": manages,
  "finance.journal.post": manages,
  "finance.expense.record": manages,
  "finance.book.manage": manages,
  "finance.account.manage": manages,
  "finance.bank.reconcile": manages,
  "finance.correction.request": manages,
  "finance.correction.approve": manages,
  "finance.budget.manage": manages,
};

/** Bills for units exist only in the books of the society. */
const societyOnly = [
  "/dues",
  "/bills",
  "/billing",
  "/meters",
  "/payments",
  "/payment-reports",
  "/deposits",
  "/payers",
  "/payer-bills",
];

// The choice belongs to a tab of the browser, so that two of them can show different books.
const changed = "accounts-chosen";
const chosenKey = (societyId: string) => `accounts-of:${societyId}`;
function follow(notify: () => void) {
  window.addEventListener(changed, notify);
  return () => window.removeEventListener(changed, notify);
}

/** Makes the accounts screens show the books of a club by its ID, or those of the "society". */
export function chooseBooks(societyId: string, owner: string) {
  sessionStorage.setItem(chosenKey(societyId), owner);
  window.dispatchEvent(new Event(changed));
}

/** The ID of the club that was chosen last, or "society". Null before anybody chose. */
export function useChosenBooks(societyId: string) {
  return useSyncExternalStore(
    follow,
    () => sessionStorage.getItem(chosenKey(societyId)),
    () => null,
  );
}

/**
 * Whose books are on the screen, and what the person may do in them. A record names its own book; otherwise
 * it is the one that was chosen last, or the first.
 */
export function useBooks(bookId?: string) {
  const { can, me, societyId } = useCurrent();
  const path = usePathname();
  const inClubs = can(views);
  const ofSociety = can("finance.report.view");
  const clubs = useClubs(inClubs);
  const chosen = useChosenBooks(societyId);
  const mine = clubs.data?.filter((club) => club.can.includes(views)) ?? [];
  const owners: (ClubListItem | null)[] = [...(ofSociety || !inClubs ? [null] : []), ...mine];
  const books = useQueries({
    queries: owners.map((club) => ({
      queryKey: ["books", societyId, club?.id ?? null],
      queryFn: async (): Promise<Book | null> =>
        (
          await call(
            club
              ? api.GET("/clubs/{clubId}/books", { params: { path: { clubId: club.id } } })
              : api.GET("/societies/{societyId}/books", { params: { path: { societyId } } }),
          )
        ).data[0] ?? null,
    })),
  });
  const wanted = bookId
    ? owners.findIndex((_, i) => books[i]!.data?.id === bookId)
    : societyOnly.some((place) => path === place || path.startsWith(`${place}/`))
      ? owners.indexOf(null)
      : owners.findIndex((club) => (club?.id ?? "society") === chosen);
  const at = Math.max(0, wanted);
  const club = owners[at] ?? null;
  const shown = bookId && wanted >= 0 ? (club?.id ?? "society") : undefined;
  useEffect(() => {
    // Links from the record lead to screens of the same books.
    if (shown && shown !== chosen) chooseBooks(societyId, shown);
  }, [shown, chosen, societyId]);
  const allowed = (permission: string) =>
    club ? club.can.includes(inClub[permission] ?? "") : can(permission);
  return {
    me,
    societyId,
    /** Null for the books of the society. */
    club,
    owners,
    place: club ? ("club" as const) : ("society" as const),
    can: allowed,
    /** Like `can`, for what changes something. */
    may: (permission: string) => allowed(permission) && !me.context.read_only,
    /** One set of books, or none as long as nobody opened them. */
    book: books[at] ?? { data: undefined, error: clubs.error, refetch: clubs.refetch },
  };
}

export const useBook = () => useBooks().book;

export function useAccounts(bookId: string, enabled = true) {
  return useQuery({
    enabled,
    queryKey: ["book-accounts", bookId],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/accounts", { params: { path: { bookId } } }))).data,
  });
}

export function useMoneyAccounts(bookId: string, enabled = true) {
  return useQuery({
    enabled,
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
