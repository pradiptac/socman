import type { ReactNode } from "react";

import { cn } from "@/lib/cn";

type Figure = { label: string; value: ReactNode; attention?: boolean };

/** The numbers that a screen is about, each in its own card. The first is what most people come for. */
export function Figures({ items }: { items: Figure[] }) {
  return (
    <dl className="mb-6 flex flex-wrap gap-4">
      {items.map(({ label, value, attention }, i) => (
        <div
          key={label}
          className="min-w-40 grow rounded-xl border border-border/70 bg-card px-5 py-4 shadow-sm"
        >
          <dt className="text-sm text-muted-foreground">{label}</dt>
          <dd>
            <Big className={cn(i > 0 && "text-2xl", attention && "text-destructive")}>{value}</Big>
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** A number that stands for itself. */
export function Big({ className, children }: { className?: string; children: ReactNode }) {
  return <span className={cn("text-3xl font-semibold tabular-nums", className)}>{children}</span>;
}
