"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/** The kinds of requests, each with the team that gets them. */
export function useCategories() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["ticket-categories", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/ticket-categories", { params: { path: { societyId } } }),
        )
      ).data,
  });
}

/** Those that can be chosen, and the one that a record already has. */
export const categoryChoices = (
  categories: { id: string; name: string; status: string }[] | undefined,
  current?: string,
): [string, string][] =>
  (categories ?? [])
    .filter((category) => category.status === "active" || category.id === current)
    .map((category) => [category.id, category.name]);

/** The details of one kind that can be chosen, and the one that a record already has. */
export const detailChoices = (
  categories:
    | {
        id: string;
        subcategories: { id: string; name: string; status: string }[];
      }[]
    | undefined,
  kind: string,
  current?: string | null,
) =>
  categoryChoices(
    categories?.find((category) => category.id === kind)?.subcategories,
    current ?? undefined,
  );
