import { Star } from "lucide-react";
import { useId } from "react";

import { t } from "@/lib/language";

/** One to five stars, which work with the keys like any other choice. */
export function Stars({
  value,
  onChange,
}: {
  value: number | null;
  onChange: (stars: number) => void;
}) {
  const name = useId();
  return (
    <div className="flex gap-1">
      {[1, 2, 3, 4, 5].map((stars) => (
        <label
          key={stars}
          className="grid size-12 cursor-pointer place-items-center rounded-lg has-focus-visible:outline-2 has-focus-visible:outline-primary"
        >
          <input
            type="radio"
            name={name}
            className="sr-only"
            aria-label={t("{stars} of 5 stars", { stars })}
            checked={value === stars}
            onChange={() => onChange(stars)}
          />
          <Star
            aria-hidden
            className={
              stars <= (value ?? 0)
                ? "size-8 fill-primary text-primary"
                : "size-8 text-muted-foreground"
            }
          />
        </label>
      ))}
    </div>
  );
}
