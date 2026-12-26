import { useId } from "react";
import { t } from "@/lib/language";

/** The first and the last day of what a screen shows, or one day alone. */
export function Days({
  from,
  until,
  set,
  single = false,
}: {
  from: string;
  until: string;
  set: (change: { from?: string; until?: string }) => void;
  single?: boolean;
}) {
  const id = useId();
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      {!single && (
        <span className="flex items-center gap-2">
          <label htmlFor={`${id}-from`}>{t("From")}</label>
          <input
            id={`${id}-from`}
            type="date"
            className="control w-auto"
            value={from}
            onChange={(event) => event.target.value && set({ from: event.target.value })}
          />
        </span>
      )}
      <span className="flex items-center gap-2">
        <label htmlFor={`${id}-until`}>{single ? t("On") : t("until")}</label>
        <input
          id={`${id}-until`}
          type="date"
          className="control w-auto"
          value={until}
          onChange={(event) => event.target.value && set({ until: event.target.value })}
        />
      </span>
    </div>
  );
}
