import type { ReactNode } from "react";

import { cn } from "@/lib/cn";

/** What happened, one thing after the other. After the timeline of ReUI. */
export function Timeline({ children }: { children: ReactNode }) {
  return <ol className="p-4 sm:p-6">{children}</ol>;
}

export function Moment({
  attention = false,
  className,
  children,
}: {
  attention?: boolean;
  className?: string;
  children: ReactNode;
}) {
  return (
    <li className="relative pb-5 pl-7 before:absolute before:top-3 before:bottom-[-0.75rem] before:left-[0.4375rem] before:w-px before:bg-border last:pb-0 last:before:hidden">
      <span
        aria-hidden
        className={cn(
          "absolute top-1.5 left-0 size-[0.9375rem] rounded-full border-[3px] border-card ring-1",
          attention ? "bg-warning ring-foreground/50" : "bg-primary ring-primary",
        )}
      />
      <div className={className}>{children}</div>
    </li>
  );
}
