import type { LucideIcon } from "lucide-react";

import { cn } from "@/lib/cn";

const tones = {
  mint: "bg-mint-soft text-mint",
  sky: "bg-sky-soft text-sky",
  sun: "bg-sun-soft text-sun",
  iris: "bg-iris-soft text-iris",
};
export type Tone = keyof typeof tones;

/** A round icon in front of a figure or an entry. The words beside it say what it stands for. */
export function Round({
  Icon,
  tone = "mint",
  className,
}: {
  Icon: LucideIcon;
  tone?: Tone;
  className?: string;
}) {
  return (
    <span
      aria-hidden
      className={cn(
        "grid size-10 shrink-0 place-items-center rounded-full",
        tones[tone],
        className,
      )}
    >
      <Icon className="size-1/2" />
    </span>
  );
}
