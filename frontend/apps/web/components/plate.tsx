import { cn } from "@/lib/cn";

/** The enamel name plate. It names the place that every action on the screen applies to. */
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
      <span className="block leading-tight font-bold break-words">{name}</span>
      {detail && <span className="mt-0.5 block text-sm leading-snug">{detail}</span>}
    </span>
  );
}
