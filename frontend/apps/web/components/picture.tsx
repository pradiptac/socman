"use client";

import { useQuery } from "@tanstack/react-query";
import { ImageOff } from "lucide-react";

import { cn } from "@/lib/cn";
import type { Download } from "@/lib/api/client";

import { onceChecked } from "./open-file";

/** A stored photo. Its address is private and works for a minute, so it is fetched when the photo is shown. */
export function Picture({
  id,
  alt,
  className,
  read,
}: {
  /** What tells this photo from every other. */
  id: readonly unknown[];
  alt: string;
  className?: string;
  read: () => Promise<{ data: Download }>;
}) {
  const link = useQuery({
    queryKey: ["picture", ...id],
    queryFn: async () => (await onceChecked(read)).data.url,
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  const box = cn("bg-muted object-cover", className);
  if (!link.data)
    return (
      <span className={cn("grid place-items-center text-muted-foreground", box)}>
        {link.error && <ImageOff aria-hidden className="size-6" />}
        {link.error && alt && <span className="sr-only">{alt}</span>}
      </span>
    );
  // No server resizes it on the way, because only this reader may have it.
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={link.data} alt={alt} className={box} />;
}
