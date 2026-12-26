"use client";

import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";

import { SearchField } from "@/components/search-field";
import { Button, Field } from "@/components/ui";
import { api, call, type ClubNeighbour } from "@/lib/api/client";
import { t } from "@/lib/language";

import { useClub } from "./data";

/** Someone who is on a membership already, a resident, or anyone else by name. */
export type NewPerson = {
  id?: string | null;
  resident_id?: string | null;
  name: string;
  email?: string | null;
  phone?: string | null;
};

/** Who shares a membership. Members choose from their own home, and the club from all residents. */
export function PeopleFields({
  clubId,
  household = false,
  label,
  value,
  error,
  onChange,
}: {
  clubId: string;
  household?: boolean;
  label: string;
  value: NewPerson[];
  error?: string;
  onChange: (people: NewPerson[]) => void;
}) {
  const club = useClub(clubId);
  const id = useId();
  const [outsider, setOutsider] = useState(false);
  const home = useQuery({
    queryKey: ["club-household", clubId],
    enabled: household,
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}/household", { params: { path: { clubId } } }))).data,
  });
  const add = (person: NewPerson) => onChange([...value, person]);
  const addResident = ({ id: resident_id, name }: ClubNeighbour) => {
    if (!value.some((person) => person.resident_id === resident_id)) add({ resident_id, name });
  };
  const others =
    home.data?.filter(
      (person) => !person.you && !value.some((chosen) => chosen.name === person.name),
    ) ?? [];
  return (
    <fieldset className="space-y-3" aria-describedby={error && `${id}-error`}>
      <legend className="font-medium">{label}</legend>
      {value.length > 0 && (
        <ul className="divide-y divide-border rounded-md border border-border">
          {value.map((person, i) => (
            <li key={i} className="flex items-center justify-between gap-4 px-3">
              {person.name}
              <Button variant="quiet" onClick={() => onChange(value.filter((_, at) => at !== i))}>
                {t("Remove")}
                <span className="sr-only"> {person.name}</span>
              </Button>
            </li>
          ))}
        </ul>
      )}
      {error && (
        <p id={`${id}-error`} className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
      {household ? (
        others.length > 0 ? (
          <div className="flex flex-wrap gap-2">
            {others.map((person) => (
              <Button key={person.id} onClick={() => addResident(person)}>
                {t("Add {name}", { name: person.name })}
              </Button>
            ))}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">
            {t("Nobody else is recorded in your home. The office of the society can add them.")}
          </p>
        )
      ) : (
        <ResidentField clubId={clubId} onPick={addResident} />
      )}
      {!household &&
        club.data?.accepts_outsiders &&
        (outsider ? (
          <Outsider
            onAdd={(person) => {
              setOutsider(false);
              add(person);
            }}
          />
        ) : (
          <Button variant="quiet" onClick={() => setOutsider(true)}>
            {t("Add someone from outside the society")}
          </Button>
        ))}
    </fieldset>
  );
}

function ResidentField({
  clubId,
  onPick,
}: {
  clubId: string;
  onPick: (person: ClubNeighbour) => void;
}) {
  return (
    <SearchField<ClubNeighbour>
      label={t("Find a resident or owner")}
      placeholder={t("Name, or number of the unit")}
      list={t("Residents and owners")}
      another={t("Choose another")}
      queryKey={["club-residents", clubId]}
      search={async (search) =>
        (
          await call(
            api.GET("/clubs/{clubId}/residents", {
              params: { path: { clubId }, query: { search } },
            }),
          )
        ).data
      }
      describe={(person) => [person.name, person.units]}
      value={null}
      onChange={(person) => person && onPick(person)}
    />
  );
}

function Outsider({ onAdd }: { onAdd: (person: NewPerson) => void }) {
  const [person, setPerson] = useState({ name: "", email: "", phone: "" });
  const [missing, setMissing] = useState(false);
  const set = (change: Partial<typeof person>) => setPerson({ ...person, ...change });
  return (
    <div className="space-y-3 rounded-md border border-border p-3">
      <Field label={t("Name")} error={missing ? t("This is required.") : undefined}>
        {(props) => (
          <input
            autoComplete="off"
            {...props}
            value={person.name}
            onChange={(event) => set({ name: event.target.value })}
          />
        )}
      </Field>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={t("Email (optional)")}>
          {(props) => (
            <input
              type="email"
              autoComplete="off"
              {...props}
              value={person.email}
              onChange={(event) => set({ email: event.target.value })}
            />
          )}
        </Field>
        <Field label={t("Phone (optional)")}>
          {(props) => (
            <input
              type="tel"
              autoComplete="off"
              {...props}
              value={person.phone}
              onChange={(event) => set({ phone: event.target.value })}
            />
          )}
        </Field>
      </div>
      <Button
        onClick={() => {
          const name = person.name.trim();
          setMissing(!name);
          if (name) {
            onAdd({ name, email: person.email.trim() || null, phone: person.phone.trim() || null });
          }
        }}
      >
        {t("Add this person")}
      </Button>
    </div>
  );
}
