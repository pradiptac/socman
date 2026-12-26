"use client";

import { useQuery } from "@tanstack/react-query";
import { useDeferredValue, useId, useState } from "react";

import { Button, Loaded } from "@/components/ui";
import { t } from "@/lib/language";

type Found = { id: string };

/** Finds one record by typing a part of it. */
export function SearchField<T extends Found>({
  label,
  hint,
  placeholder,
  list,
  another,
  queryKey,
  search,
  describe,
  error,
  value,
  onChange,
}: {
  label: string;
  hint?: string;
  placeholder: string;
  /** Names the list of what was found, for those who cannot see it. */
  list: string;
  /** The words on the button that takes the choice back. */
  another: string;
  queryKey: readonly unknown[];
  search: (typed: string) => Promise<T[]>;
  /** What it is called, and then what tells it from others. */
  describe: (item: T) => [string, ...(string | null)[]];
  error?: string;
  value: T | null;
  onChange: (item: T | null) => void;
}) {
  const id = useId();
  const [typed, setTyped] = useState("");
  const wanted = useDeferredValue(typed.trim());
  const query = useQuery({
    queryKey: [...queryKey, wanted],
    queryFn: () => search(wanted),
    enabled: wanted !== "",
    placeholderData: (previous) => previous,
  });
  if (value) {
    const [name, ...rest] = describe(value);
    return (
      <div>
        <p className="font-medium">{label}</p>
        <p className="flex flex-wrap items-center gap-x-4 rounded-md bg-muted px-3">
          <span className="font-semibold">{name}</span>
          {rest[0] && <span>{rest[0]}</span>}
          <Button autoFocus variant="quiet" onClick={() => onChange(null)}>
            {another}
          </Button>
        </p>
      </div>
    );
  }
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ");
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="block font-medium">
        {label}
      </label>
      {hint && (
        <p id={`${id}-hint`} className="text-sm text-muted-foreground">
          {hint}
        </p>
      )}
      <input
        id={id}
        type="search"
        autoComplete="off"
        placeholder={placeholder}
        className="control min-h-12"
        aria-invalid={!!error}
        aria-describedby={describedBy || undefined}
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
        // Enter would send the whole form.
        onKeyDown={(event) => event.key === "Enter" && event.preventDefault()}
      />
      {error && (
        <p id={`${id}-error`} className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
      {wanted && (
        <Loaded query={query}>
          {(found) => (
            <ul
              aria-label={list}
              className="max-h-56 overflow-y-auto rounded-md border border-border"
            >
              {found.length === 0 && (
                <li className="px-3 py-2 text-muted-foreground">{t("Nothing found.")}</li>
              )}
              {found.map((item) => {
                const [name, second, third] = describe(item);
                return (
                  <li key={item.id}>
                    <button
                      type="button"
                      className="flex min-h-12 w-full flex-wrap items-center gap-x-3 px-3 py-2 text-left hover:bg-muted"
                      onClick={() => {
                        setTyped("");
                        onChange(item);
                      }}
                    >
                      <span className="font-semibold">{name}</span>
                      {second && <span>{second}</span>}
                      {third && <span className="text-sm text-muted-foreground">{third}</span>}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </Loaded>
      )}
    </div>
  );
}
