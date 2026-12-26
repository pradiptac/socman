import type { ReactNode } from "react";

import { Panel } from "@/components/ui";
import { cn } from "@/lib/cn";

type Figure = { label: string; value: ReactNode; attention?: boolean };

/** The numbers that a screen is about, in one card. The first is what most people come for. */
export function Figures({ items }: { items: Figure[] }) {
  return (
    <Panel className="mb-6 overflow-hidden">
      <dl className="-mt-px -ml-px flex flex-wrap">
        {items.map(({ label, value, attention }, i) => (
          <div key={label} className="min-w-40 grow border-t border-l border-border px-5 py-4">
            <dt className="text-sm text-muted-foreground">{label}</dt>
            <dd>
              <Big className={cn(i > 0 && "text-2xl", attention && "text-destructive")}>
                {value}
              </Big>
            </dd>
          </div>
        ))}
      </dl>
    </Panel>
  );
}

/** A number in the narrow letters of a name plate. */
export function Big({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <span className={cn("text-3xl font-semibold tabular-nums [font-stretch:82%]", className)}>
      {children}
    </span>
  );
}
