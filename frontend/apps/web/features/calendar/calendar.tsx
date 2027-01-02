"use client";

import { CalendarPlus, ChevronLeft, ChevronRight } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type CalendarEntry } from "@/lib/api/client";
import { appCan, app, askApp } from "@/lib/app";
import { formatMonth, today } from "@/lib/format";
import { dates, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { calendarFile, endOf, fullTitle, kinds, more } from "./entry";

/** The hour at the society, as its day is. Somebody abroad would otherwise read the hour of another day. */
const clock = (at: string, { timezone }: CalendarEntry) =>
  dates({ timeStyle: "short", timeZone: timezone }).format(new Date(at));
const weekday = dates({ weekday: "long", day: "numeric", month: "long", timeZone: "UTC" });

const moved = (month: string, by: number) => {
  const at = new Date(`${month}-01T00:00:00Z`);
  at.setUTCMonth(at.getUTCMonth() + by);
  return at.toISOString().slice(0, 7);
};
const lastDay = (month: string) => {
  const at = new Date(`${moved(month, 1)}-01T00:00:00Z`);
  at.setUTCDate(0);
  return at.toISOString().slice(0, 10);
};

/** One month as a list, which reads the same on a phone and aloud. */
export function Calendar() {
  const { societyId } = useCurrent();
  const now = today();
  const thisMonth = now.slice(0, 7);
  const [month, setMonth] = useState(thisMonth);
  const query = useQuery({
    queryKey: ["calendar", societyId, month],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/calendar", {
            params: {
              path: { societyId },
              query: { from: `${month}-01`, until: lastDay(month) },
            },
          }),
        )
      ).data,
  });
  return (
    <>
      <PageHeader
        title={t("Calendar")}
        intro={t(
          "Meetings, bookings and days that matter to you. You see what you may see anyway.",
        )}
      />
      <div className="mb-6 flex flex-wrap items-center gap-3">
        <Button aria-label={t("Month before")} onClick={() => setMonth(moved(month, -1))}>
          <ChevronLeft aria-hidden />
        </Button>
        <h2 aria-live="polite" className="min-w-44 text-center text-xl">
          {formatMonth(`${month}-01`)}
        </h2>
        <Button aria-label={t("Month after")} onClick={() => setMonth(moved(month, 1))}>
          <ChevronRight aria-hidden />
        </Button>
        {month !== thisMonth && (
          <Button variant="quiet" onClick={() => setMonth(thisMonth)}>
            {t("This month")}
          </Button>
        )}
      </div>
      <Loaded query={query}>
        {(entries) => {
          const days = [...new Set(entries.map((entry) => entry.day))];
          if (days.length === 0)
            return (
              <Panel>
                <Empty>{t("There is nothing for you in this month.")}</Empty>
              </Panel>
            );
          return (
            <ol className="max-w-3xl space-y-6">
              {days.map((day) => (
                <li key={day} className={day < now ? "text-muted-foreground" : undefined}>
                  <h3 className="mb-2">
                    {weekday.format(new Date(day))}
                    {day === now && <span className="text-primary">{t(", today")}</span>}
                  </h3>
                  <Panel>
                    <ul className="divide-y divide-border">
                      {entries
                        .filter((entry) => entry.day === day)
                        .map((entry) => (
                          <Entry key={`${entry.kind}-${entry.id}`} entry={entry} />
                        ))}
                    </ul>
                  </Panel>
                </li>
              ))}
            </ol>
          );
        }}
      </Loaded>
    </>
  );
}

function Entry({ entry }: { entry: CalendarEntry }) {
  const { name, href } = kinds[entry.kind];
  const time = entry.starts_at && clock(entry.starts_at, entry);
  const [failed, setFailed] = useState(false);
  return (
    <li className="flex flex-wrap items-center gap-x-5 gap-y-1 px-4 py-3">
      <span className="w-20 shrink-0 text-sm font-medium">{time ?? t("All day")}</span>
      <div className="min-w-0 grow basis-52">
        <Link href={href(entry.id)} className="link font-semibold break-words">
          {entry.title || t("without a number")}
        </Link>
        <p className="text-sm text-muted-foreground">
          {[
            name(),
            entry.ends_at && t("until {time}", { time: clock(entry.ends_at, entry) }),
            more(entry),
          ]
            .filter(Boolean)
            .join(", ")}
        </p>
      </div>
      {/* An app that is older than this, or an iPhone, has no way to do it, so it gets no button. */}
      {(!app() || appCan("calendar")) && (
        <Button
          variant="quiet"
          onClick={() =>
            keep(entry).then(
              () => setFailed(false),
              () => setFailed(true),
            )
          }
        >
          <CalendarPlus aria-hidden />
          {t("Into my calendar")}
          <span className="sr-only">: {entry.title}</span>
        </Button>
      )}
      {failed && (
        <p role="alert" className="w-full text-sm">
          {t("It did not work. Is there a calendar app on this phone?")}
        </p>
      )}
    </li>
  );
}

/** Gives one entry to the calendar of the phone. Later changes here do not reach it. */
async function keep(entry: CalendarEntry) {
  if (app()) {
    await askApp("calendar", {
      title: fullTitle(entry),
      place: entry.place,
      starts: entry.starts_at ?? `${entry.day}T00:00:00Z`,
      ends: entry.starts_at ? endOf(entry) : `${entry.day}T00:00:00Z`,
      allDay: entry.starts_at === null,
    });
    return;
  }
  const address = URL.createObjectURL(
    new Blob([calendarFile(entry)], { type: "text/calendar;charset=utf-8" }),
  );
  const link = document.createElement("a");
  link.href = address;
  link.download = `${entry.day}.ics`;
  link.click();
  // Safari reads it a moment after the click.
  setTimeout(() => URL.revokeObjectURL(address), 60_000);
}
