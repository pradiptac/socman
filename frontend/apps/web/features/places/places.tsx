"use client";

import Link from "next/link";

import { Empty, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { count, t } from "@/lib/language";

import { lastDayOf, usePauses, usePlaces } from "./data";
import { PlaceTabs } from "./tabs";
import { priceWords } from "./words";

/** What can be booked in the society, for everyone. */
export function Places() {
  const places = usePlaces();
  const pauses = usePauses();
  return (
    <>
      <PlaceTabs />
      <PageHeader
        title={t("Shared places")}
        intro={t("Book the hall, the guest room or another place of the society.")}
      />
      {places.data && !places.data.can.includes("see_all") && !!pauses.data?.length && (
        <div className="mb-6 space-y-3">
          {pauses.data.map((pause) => (
            <Notice key={pause.id} tone="warning">
              {t(
                "{unit} cannot book until {day}, because bookings were often cancelled late or not used. The office can help.",
                { unit: pause.unit_code, day: lastDayOf(pause) },
              )}
            </Notice>
          ))}
        </div>
      )}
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
