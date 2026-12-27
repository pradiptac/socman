"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import type { Kind } from "./words";

/** With each advert comes a photo, so a page is short. */
const limit = 20;

export function useAdverts({
  list,
  kinds = [],
  search = "",
}: {
  /** Left out, it is what neighbours can see. */
  list?: "mine" | "reported" | "removed";
  kinds?: Kind[];
  search?: string;
}) {
  const { societyId } = useCurrent();
  return usePages(["adverts", societyId, list, kinds, search], (cursor) =>
    call(
      api.GET("/societies/{societyId}/adverts", {
        params: { path: { societyId }, query: { cursor, limit, list, kind: kinds, search } },
      }),
    ),
  );
}

export function useMarketRules() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["community-settings", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/community-settings", {
            params: { path: { societyId } },
          }),
        )
      ).data,
  });
}

export const readPhoto = (id: string) => () =>
  call(api.GET("/advert-photos/{advertPhotoId}", { params: { path: { advertPhotoId: id } } }));
