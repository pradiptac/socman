"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call } from "@/lib/api/client";

/** The logo of a society. Every screen is right without it, so a failure stays silent. */
export function useSocietyLogo(society: { id: string | null; logo_id: string | null }) {
  return useQuery({
    // Another picture has another ID, so nobody goes on seeing the old one.
    queryKey: ["society-logo", society.id, society.logo_id],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/logo", { params: { path: { societyId: society.id! } } }),
        )
      ).data.url,
    enabled: !!society.id && !!society.logo_id,
    // A link works for a minute, and is used at once.
    staleTime: Infinity,
    gcTime: 0,
    retry: 3,
    retryDelay: 1500, // A new file is checked for viruses first.
  }).data;
}

export function SocietyLogo({
  society,
  className,
}: {
  society: { id: string | null; logo_id: string | null };
  className: string;
}) {
  const url = useSocietyLogo(society);
  // The address is private and works for a minute, so no server resizes it on the way.
  // eslint-disable-next-line @next/next/no-img-element
  return url ? <img src={url} alt="" className={className} /> : null;
}
