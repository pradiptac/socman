"use client";

import { useInfiniteQuery } from "@tanstack/react-query";

type Page<T> = { data: T[]; meta: { next_cursor?: string } };

/** Reads a cursor-paged list. `data` holds the rows of every page loaded so far. */
export function usePages<T>(
  key: readonly unknown[],
  read: (cursor?: string) => Promise<Page<T>>,
  enabled = true,
) {
  return useInfiniteQuery({
    queryKey: key,
    enabled,
    queryFn: ({ pageParam }) => read(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.meta.next_cursor,
    select: (result) => result.pages.flatMap((page) => page.data),
  });
}
