"use client";

import Link from "next/link";
import { z } from "zod";
import { useState } from "react";

import { ActionDialog, Done, FormDialog, Input } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import {
  ApiError,
  api,
  call,
  type Club,
  type ClubClosure,
  type ClubFacility,
} from "@/lib/api/client";
import { text } from "@/lib/forms";
import { count, say, t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { formatSpan } from "./booking-list";
import { OpeningTimes, priceWords } from "./club";
import { useFacilities } from "./data";
import { FacilityForm } from "./facility-form";
import { InClub, useMayIn } from "./frame";
import { Menu } from "./menu";

export function FacilityDetails({ clubId, id }: { clubId: string; id: string }) {
  const facilities = useFacilities(clubId);
  return (
    <InClub id={clubId}>
      {(club) => (
        <Loaded query={facilities}>
          {(rows) => {
            const facility = rows.find((row) => row.id === id);
            return facility ? (
              <Details club={club} facility={facility} />
            ) : (
              <Notice tone="error">
                {t("This facility does not exist or you cannot see it.")}
              </Notice>
            );
          }}
        </Loaded>
      )}
    </InClub>
  );
}

type Open = { name: "edit" | "close" } | { name: "reopen"; closure: ClubClosure };

function Details({ club, facility }: { club: Club; facility: ClubFacility }) {
  const manages = useMayIn(club)("club.settings.manage");
  const { open, done, show, close, finish } = useDialogs<Open>();
  return (
    <>
      <PageHeader
        title={facility.name}
        intro={facility.description}
        action={
          <div className="flex flex-wrap items-center gap-3">
            {manages && (
              <>
                <Button onClick={() => show({ name: "close" })}>
                  {t("Close it for some time")}
                </Button>
                <Button onClick={() => show({ name: "edit" })}>{t("Edit")}</Button>
              </>
            )}
            {facility.status === "active" && (
              <Link href={`/clubs/${club.id}/book?facility=${facility.id}`} className="link">
                {t("See what is free")}
              </Link>
            )}
          </div>
        }
      />
      <Done message={done} />
      {facility.status === "closed" && (
        <div className="mb-6">
          <Notice tone="warning">{t("This is closed for good.")}</Notice>
        </div>
      )}
      <div className="space-y-10">
        <div className="grid gap-x-10 gap-y-8 lg:grid-cols-2">
          <Section title={t("Opening hours")}>
            <Panel className="p-6">
              <OpeningTimes facility={facility} />
            </Panel>
          </Section>
          <Section title={t("Rules")}>
            <Panel className="space-y-2 p-6">
              <p>{priceWords(facility, club.currency)}.</p>
              <p>
                {facility.max_guests > 0
                  ? t("A member can bring {value}.", {
                      value: count(facility.max_guests, "guest", "guests"),
                    })
                  : t("Guests cannot come along.")}
              </p>
              <p>
                {t("It can be booked {value} ahead{max_open}.", {
                  value: count(facility.book_ahead_days, "day", "days"),
                  max_open:
                    facility.max_open !== null &&
                    t(", with at most {value} at once for each membership", {
                      value: count(facility.max_open, "booking", "bookings"),
                    }),
                })}
              </p>
            </Panel>
          </Section>
        </div>
        {facility.kind === "restaurant" && (
          <Menu facilityId={facility.id} currency={club.currency} manages={manages} />
        )}
        <Section title={t("What can be booked")}>
          <Panel>
            <ul className="divide-y divide-border">
              {facility.resources
                .filter((row) => manages || row.status === "active")
                .map((row) => (
                  <li
                    key={row.id}
                    className="flex flex-wrap justify-between gap-x-6 px-4 py-3 sm:px-6"
                  >
                    <span className="font-medium">
                      {row.name} {row.status === "closed" && <Badge>{t("Not in use")}</Badge>}
                    </span>
                    <span className="text-muted-foreground">
                      {t("for {value}", { value: count(row.capacity, "person", "people") })}
                    </span>
                  </li>
                ))}
            </ul>
          </Panel>
        </Section>
        {(manages || facility.closures.length > 0) && (
          <Section title={t("Closed at other times")}>
            <Panel>
              {facility.closures.length === 0 && <Empty>{t("Nothing is planned.")}</Empty>}
              <ul className="divide-y divide-border">
                {facility.closures.map((closure) => (
                  <li
                    key={closure.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3 sm:px-6"
                  >
                    <span>
                      <span className="font-medium">{closure.reason}</span>
                      <span className="block text-sm text-muted-foreground">
                        {formatSpan(closure.starts_at, closure.ends_at)}
                      </span>
                    </span>
                    {manages && (
                      <Button variant="quiet" onClick={() => show({ name: "reopen", closure })}>
                        {t("Open again")}
                        <span className="sr-only">: {closure.reason}</span>
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            </Panel>
          </Section>
        )}
      </div>
      {open?.name === "edit" && (
        <FacilityForm
          clubId={club.id}
          currency={club.currency}
          facility={facility}
          onClose={close}
          onDone={() => finish(t("The changes were saved."))}
        />
      )}
      {open?.name === "close" && (
        <CloseFor
          facility={facility}
          onClose={close}
          onDone={() => finish(t("It is closed in that time."))}
        />
      )}
      {open?.name === "reopen" && (
        <ActionDialog
          title={t("Open {name} again?", { name: facility.name })}
          confirm={t("Open it again")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/facility-closures/{facilityClosureId}/remove", {
                params: { path: { facilityClosureId: open.closure.id } },
              }),
            );
            await finish(t("It can be booked again."));
          }}
        >
          <p>
            {t("{starts_at} can be booked again.", {
              starts_at: formatSpan(open.closure.starts_at, open.closure.ends_at),
            })}
          </p>
        </ActionDialog>
      )}
    </>
  );
}

const closeForm = z.object({
  starts_at: z.string().min(1, say("Choose a day and time.")),
  ends_at: z.string().min(1, say("Choose a day and time.")),
  reason: text(200),
});

function CloseFor({
  facility,
  onClose,
  onDone,
}: {
  facility: ClubFacility;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  // Set once the API says that something is booked in this time.
  const [booked, setBooked] = useState<{ message: string; at: string }>();
  const at = (values: { starts_at: string; ends_at: string }) =>
    `${values.starts_at} ${values.ends_at}`;
  return (
    <FormDialog
      title={t("Close {name} for some time", { name: facility.name })}
      schema={closeForm}
      defaults={{ starts_at: "", ends_at: "", reason: "" }}
      save={booked ? t("Close and cancel the bookings") : t("Close it")}
      tone="danger"
      onClose={onClose}
      onSave={async (values) => {
        try {
          await call(
            api.POST("/facilities/{facilityId}/closures", {
              params: { path: { facilityId: facility.id } },
              body: {
                starts_at: new Date(values.starts_at).toISOString(),
                ends_at: new Date(values.ends_at).toISOString(),
                reason: values.reason,
                // Agreed to for exactly the time that was shown.
                cancel_bookings: booked?.at === at(values),
              },
            }),
          );
        } catch (error) {
          if (!(error instanceof ApiError) || error.code !== "BOOKED_TIMES") throw error;
          setBooked({ message: error.message, at: at(values) });
          return;
        }
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="starts_at" type="datetime-local" label={t("From")} />
          <Input form={form} name="ends_at" type="datetime-local" label={t("Until")} />
          <Input form={form} name="reason" label={t("Reason")} hint={t("Members can read it.")} />
          {booked && (
            <Notice tone="warning">
              {t("{message} Everyone who booked is told and gets the full price back.", {
                message: booked.message,
              })}
            </Notice>
          )}
        </>
      )}
    </FormDialog>
  );
}
