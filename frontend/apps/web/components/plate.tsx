import { Building2 } from "lucide-react";

import { cn } from "@/lib/cn";

/** The name plate. It names the place that every action on the screen applies to. */
export function Plate({
  name,
  detail,
  className = "",
}: {
  name: string;
  detail?: string;
  className?: string;
}) {
  return (
    <span className={cn("plate", className)}>
      <span
        aria-hidden
        className="grid size-[1.75em] shrink-0 place-items-center rounded-lg bg-white/15"
      >
        <Building2 className="size-[1.15em]" />
      </span>
      <span className="min-w-0">
        <span className="block leading-tight font-semibold break-words">{name}</span>
        {detail && <span className="mt-0.5 block text-xs leading-snug font-medium">{detail}</span>}
      </span>
    </span>
  );
}
