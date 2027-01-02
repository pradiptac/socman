"use client";

import { Building2 } from "lucide-react";

import { cn } from "@/lib/cn";

import { useSocietyLogo } from "./society-logo";

const none = { id: null, logo_id: null };

/** The name plate. It names the place that every action on the screen applies to. */
export function Plate({
  name,
  detail,
  logo,
  className = "",
}: {
  name: string;
  detail?: string;
  /** The society whose logo stands in front, if it has one. */
  logo?: { id: string | null; logo_id: string | null };
  className?: string;
}) {
  const url = useSocietyLogo(logo ?? none);
  return (
    <span className={cn("plate", className)}>
      <span
        aria-hidden
        className={cn(
          "grid size-[1.75em] shrink-0 place-items-center overflow-hidden rounded-lg",
          url ? "bg-white p-px" : "bg-white/15",
        )}
      >
        {url ? (
          // A private address that works for a minute, so no server resizes it on the way.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={url} alt="" className="size-full object-contain" />
        ) : (
          <Building2 className="size-[1.15em]" />
        )}
      </span>
      <span className="min-w-0">
        <span className="block leading-tight font-semibold break-words">{name}</span>
        {detail && <span className="mt-0.5 block text-xs leading-snug font-medium">{detail}</span>}
      </span>
    </span>
  );
}
