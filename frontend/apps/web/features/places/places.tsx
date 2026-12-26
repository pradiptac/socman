"use client";

import Link from "next/link";

import { Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { count, t } from "@/lib/language";

import { usePlaces } from "./data";
import { PlaceTabs } from "./tabs";
import { priceWords } from "./words";

/** What can be booked in the society, for everyone. */
export function Places() {
  const places = usePlaces();
  return (
    <>
      <PlaceTabs />
      <PageHeader
        title={t("Shared places")}
        intro={t("Book the hall, the guest room or another place of the society.")}
      />
      <Loaded query={places}>
        {({ items, currency }) => {
          const open = items.filter((place) => place.status === "active");
          return (
            <Panel>
              {open.length === 0 && <Empty>{t("Nothing can be booked here yet.")}</Empty>}
              <ul className="divide-y divide-border">
                {open.map((place) => (
                  <li
                    key={place.id}
                    className="grid gap-x-8 gap-y-1 px-4 py-4 sm:grid-cols-[1fr_auto] sm:px-6"
                  >
                    <div>
                      <Link href={`/places/${place.id}`} className="link text-lg">
                        {place.name}
                      </Link>
                      {place.description && (
                        <p className="max-w-prose break-words">{place.description}</p>
                      )}
                      <p className="text-sm text-muted-foreground">
                        {t("For up to {people}", {
                          people: count(place.max_people, "person", "people"),
                        })}
                        {place.needs_approval && `. ${t("The office confirms each booking")}`}.
                      </p>
                    </div>
                    <p className="font-medium">{priceWords(place, currency)}</p>
                  </li>
                ))}
              </ul>
            </Panel>
          );
        }}
      </Loaded>
    </>
  );
}
