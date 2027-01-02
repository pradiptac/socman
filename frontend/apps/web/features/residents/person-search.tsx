"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useId, useRef, useState } from "react";

import { Button, Loaded } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";

export type Person = { id: string; name: string };

/** Finds someone in the society's register. */
function PersonSearch({
  label,
  hint,
  error,
  without = [],
  onPick,
}: {
  label: string;
  hint?: string;
  error?: string;
  without?: string[];
  onPick: (person: Person) => void;
}) {
  const id = useId();
  const { societyId } = useCurrent();
  const field = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const people = useQuery({
    queryKey: ["residents", societyId, "search", search],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/residents", {
            params: { path: { societyId }, query: { search } },
          }),
        )
      ).data,
    placeholderData: (previous) => previous,
  });
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="block font-medium">
        {label}
      </label>
      <p id={`${id}-hint`} className="text-sm text-muted-foreground">
        {hint ?? (
          <>
            {tx(
              "Someone who is missing here has to be added under <1>Residents</1> first.",
              {},
              {
                1: (inner) => (
                  <Link href="/residents" className="link">
                    {inner}
                  </Link>
                ),
              },
            )}
          </>
        )}
      </p>
      <input
        ref={field}
        id={id}
        type="search"
        autoComplete="off"
        placeholder={t("Search by name")}
        className="control"
        aria-invalid={!!error}
        aria-describedby={error ? `${id}-hint ${id}-error` : `${id}-hint`}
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
      <Loaded query={people}>
        {(all) => {
          const found = all.filter((person) => !without.includes(person.id));
          return (
            <ul
              aria-label={t("People found")}
              className="max-h-48 overflow-y-auto rounded-md border border-border"
            >
              {found.length === 0 && (
                <li className="px-3 py-2 text-muted-foreground">{t("Nobody found.")}</li>
              )}
              {found.map((person) => (
                <li key={person.id}>
                  <button
                    type="button"
                    className="flex min-h-11 w-full flex-wrap items-center gap-x-3 px-3 py-2 text-left hover:bg-muted"
                    onClick={() => {
                      onPick({ id: person.id, name: person.display_name });
                      setTyped("");
                      field.current?.focus();
                    }}
                  >
                    <span className="font-medium">{person.display_name}</span>
                    <span className="text-sm text-muted-foreground">
                      {person.current_units || person.email}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          );
        }}
      </Loaded>
    </div>
  );
}

/** One person. */
export function PersonField({
  label,
  hint,
  error,
  value,
  onChange,
}: {
  label: string;
  hint?: string;
  error?: string;
  value: Person | null;
  onChange: (person: Person | null) => void;
}) {
  if (!value) return <PersonSearch label={label} hint={hint} error={error} onPick={onChange} />;
  return (
    <div>
      <p className="font-medium">{label}</p>
      <p className="flex flex-wrap items-center gap-x-4 rounded-md bg-muted px-3">
        <span className="font-semibold">{value.name}</span>
        {/* The search field that had the focus is gone. */}
        <Button autoFocus variant="quiet" onClick={() => onChange(null)}>
          {t("Choose someone else")}
        </Button>
      </p>
      {error && <p className="text-sm font-medium text-destructive">{error}</p>}
    </div>
  );
}

/** Several people, each with details of their own. */
export function PeopleField({
  label,
  hint,
  error,
  people,
  onAdd,
  onRemove,
  children,
}: {
  label: string;
  hint?: string;
  error?: string;
  people: Person[];
  onAdd: (person: Person) => void;
  onRemove: (index: number) => void;
  children: (index: number, person: Person) => React.ReactNode;
}) {
  return (
    <div className="space-y-3">
      {people.length > 0 && (
        <ul aria-label={t("People chosen")} className="space-y-2">
          {people.map((person, index) => (
            <li key={person.id} className="rounded-md bg-muted px-3 py-2">
              <div className="flex flex-wrap items-center justify-between gap-x-4">
                <span className="font-semibold">{person.name}</span>
                <Button variant="quiet" onClick={() => onRemove(index)}>
                  {t("Remove")}
                  <span className="sr-only"> {person.name}</span>
                </Button>
              </div>
              {children(index, person)}
            </li>
          ))}
        </ul>
      )}
      <PersonSearch
        label={label}
        hint={hint}
        error={error}
        without={people.map((person) => person.id)}
        onPick={onAdd}
      />
    </div>
  );
}
