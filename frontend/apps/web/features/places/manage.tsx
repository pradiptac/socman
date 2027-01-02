"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Tick } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { formatSpan } from "@/features/clubs/booking-list";
import { api, ApiError, call, type Place, type PlaceGroup } from "@/lib/api/client";
import { text, wholeNumber } from "@/lib/forms";
import { formatMoney } from "@/lib/format";
import { count } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { usePlaces } from "./data";
import { GroupForm } from "./group-form";
import { HolidaysOf } from "./holidays-of";
import { PlaceForm } from "./place-form";
import { PlaceTabs } from "./tabs";
import { priceWords } from "./words";

type Open =
  | { name: "place" | "close"; place?: Place }
  | { name: "reopen"; place: Place; closure: Place["closures"][0] }
  | { name: "late" }
  | { name: "holidays"; place: Place }
  | { name: "group"; group?: PlaceGroup }
  | { name: "ungroup"; group: PlaceGroup };

/** The places that can be booked, with their prices and rules, for the office. */
export function Manage() {
  const { may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const places = usePlaces();
  const settings = useQuery({
    queryKey: ["place-settings", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/place-settings", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const manages = may("amenity.place.manage");
  return (
    <>
      <PlaceTabs />
      <PageHeader
        title="Settings of shared places"
        intro="What residents can book, when, for how much, and by which rules."
      />
      <Done message={done} />
      <div className="space-y-10">
        <Section
          title="Places"
          action={
            manages &&
            settings.data && (
              <Button variant="primary" onClick={() => show({ name: "place" })}>
                <Plus aria-hidden />
                Add a place
              </Button>
            )
          }
        >
          <Loaded query={places}>
            {({ items, currency }) => (
              <Panel>
                {items.length === 0 && (
                  <Empty>There is none yet. Add the hall, a guest room or a court.</Empty>
                )}
                <ul className="divide-y divide-border">
                  {items.map((place) => (
                    <li key={place.id} className="px-4 py-4 sm:px-6">
                      <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
                        <div>
                          <h3 className="font-semibold">
                            {place.name} {place.status === "closed" && <Badge>Not in use</Badge>}
                          </h3>
                          <p className="text-sm text-muted-foreground">
                            {[
                              priceWords(place, currency),
                              place.deposit_minor > 0 &&
                                `deposit of ${formatMoney(place.deposit_minor, currency)}`,
                              place.needs_approval
                                ? "the office confirms each booking"
                                : "booked at once",
                              place.max_per_month !== null &&
                                `at most ${count(place.max_per_month, "booking", "bookings")} a month for each home`,
                              place.group_id &&
                                `shares a limit: ${places.data?.groups.find((group) => group.id === place.group_id)?.name}`,
                            ]
                              .filter(Boolean)
                              .join(", ")}
                            .
                          </p>
                        </div>
                        {manages && (
                          <div className="flex flex-wrap gap-x-4">
                            {place.status === "active" && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "close", place })}
                              >
                                Close for some time<span className="sr-only"> {place.name}</span>
                              </Button>
                            )}
                            {place.status === "active" && settings.data && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "holidays", place })}
                              >
                                Holidays<span className="sr-only"> of {place.name}</span>
                              </Button>
                            )}
                            {settings.data && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "place", place })}
                              >
                                Edit<span className="sr-only"> {place.name}</span>
                              </Button>
                            )}
                          </div>
                        )}
                      </div>
                      {place.closures.map((closure) => (
                        <p
                          key={closure.id}
                          className="mt-2 flex flex-wrap items-center gap-x-4 border-l-2 border-warning pl-3"
                        >
                          <span>
                            Closed {formatSpan(closure.starts_at, closure.ends_at)}:{" "}
                            {closure.reason}
                          </span>
                          {manages && (
                            <Button
                              variant="quiet"
                              onClick={() => show({ name: "reopen", place, closure })}
                            >
                              Open again
                              <span className="sr-only">
                                {" "}
                                {place.name}, {closure.reason}
                              </span>
                            </Button>
                          )}
                        </p>
                      ))}
                    </li>
                  ))}
                </ul>
              </Panel>
            )}
          </Loaded>
        </Section>
        {places.data && (manages || places.data.groups.length > 0) && (
          <Section
            title="One limit for similar places"
            action={manages && <Button onClick={() => show({ name: "group" })}>Add a limit</Button>}
          >
            <Panel>
              {places.data.groups.length === 0 && (
                <Empty>
                  There is none. With one, two tennis courts can count together, so that a home does
                  not book its share on each of them.
                </Empty>
              )}
              <ul className="divide-y divide-border">
                {places.data.groups.map((group) => (
                  <li
                    key={group.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-3 sm:px-6"
                  >
                    <div>
                      <h3 className="font-semibold">{group.name}</h3>
                      <p className="text-sm text-muted-foreground">
                        At most {count(group.max_per_month, "booking", "bookings")} a month for each
                        home, all counted together:{" "}
                        {places.data.items
                          .filter((place) => place.group_id === group.id)
                          .map((place) => place.name)
                          .join(", ") || "no place yet. Choose it under “Edit” of a place"}
                        .
                      </p>
                    </div>
                    {manages && (
                      <div className="flex flex-wrap gap-x-4">
                        <Button variant="quiet" onClick={() => show({ name: "group", group })}>
                          Edit<span className="sr-only"> {group.name}</span>
                        </Button>
                        <Button variant="quiet" onClick={() => show({ name: "ungroup", group })}>
                          Remove<span className="sr-only"> {group.name}</span>
                        </Button>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            </Panel>
          </Section>
        )}
        <Loaded query={settings}>
          {(current) => (
            <Section
              title="Homes with late bills"
              action={manages && <Button onClick={() => show({ name: "late" })}>Change</Button>}
            >
              <Panel className="px-4 py-3 sm:px-6">
                <p>
                  {current.block_late_dues
                    ? `They cannot book once a bill is more than ${count(current.block_after_days, "day", "days")} late. The office still can book for them.`
                    : "They can book like everyone else."}
                </p>
              </Panel>
            </Section>
          )}
        </Loaded>
      </div>
      {open?.name === "place" && places.data && settings.data && (
        <PlaceForm
          place={open.place}
          currency={places.data.currency}
          income={settings.data.income}
          groups={places.data.groups}
          onClose={close}
          onDone={() => finish(open.place ? "The changes were saved." : "The place was added.")}
        />
      )}
      {open?.name === "holidays" && settings.data && (
        <HolidaysOf
          place={open.place}
          known={settings.data.holidays}
          onClose={close}
          onDone={() => finish(`${open.place.name} is closed on those days.`)}
        />
      )}
      {open?.name === "group" && (
        <GroupForm
          group={open.group}
          onClose={close}
          onDone={() =>
            finish(
              open.group
                ? "The changes were saved."
                : "The limit was added. Choose it under “Edit” of each place that it is for.",
            )
          }
        />
      )}
      {open?.name === "ungroup" && (
        <ActionDialog
          title={`Remove the limit ${open.group.name}?`}
          confirm="Remove it"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/place-groups/{placeGroupId}", {
                params: { path: { placeGroupId: open.group.id } },
              }),
            );
            await finish("The limit was removed.");
          }}
        >
          <p>The places stay, each with only its own limit.</p>
        </ActionDialog>
      )}
      {open?.name === "close" && open.place && (
        <CloseFor
          place={open.place}
          onClose={close}
          onDone={() => finish(`${open.place!.name} is closed in that time.`)}
        />
      )}
      {open?.name === "reopen" && (
        <ActionDialog
          title={`Open ${open.place.name} again?`}
          confirm="Open it again"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/place-closures/{placeClosureId}", {
                params: { path: { placeClosureId: open.closure.id } },
              }),
            );
            await finish("It can be booked again.");
          }}
        >
          <p>
            {formatSpan(open.closure.starts_at, open.closure.ends_at)} can be booked again. Bookings
            that were cancelled stay cancelled.
          </p>
        </ActionDialog>
      )}
      {open?.name === "late" && settings.data && (
        <FormDialog
          title="Homes with late bills"
          schema={lateForm}
          defaults={{
            block_late_dues: settings.data.block_late_dues,
            block_after_days: String(settings.data.block_after_days),
          }}
          save="Save changes"
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PUT("/societies/{societyId}/place-settings", {
                params: { path: { societyId } },
                body: { ...values, version: settings.data.version },
              }),
            );
            await finish("The changes were saved.");
          }}
        >
          {(form) => (
            <>
              <Tick
                form={form}
                name="block_late_dues"
                label="Homes with late bills cannot book"
                hint="They read only that bookings are paused, because a tenant should not learn what the owner owes."
              />
              {form.watch("block_late_dues") && (
                <Input
                  form={form}
                  name="block_after_days"
                  inputMode="numeric"
                  label="Days a bill may be late"
                />
              )}
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

const lateForm = z.object({ block_late_dues: z.boolean(), block_after_days: wholeNumber(365) });

const closeForm = z.object({
  starts_at: z.string().min(1, "Choose a day and time."),
  ends_at: z.string().min(1, "Choose a day and time."),
  reason: text(200),
});

function CloseFor({
  place,
  onClose,
  onDone,
}: {
  place: Place;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  // Set once the API says that something is booked in this time.
  const [booked, setBooked] = useState<{ message: string; at: string }>();
  return (
    <FormDialog
      title={`Close ${place.name} for some time`}
      schema={closeForm}
      defaults={{ starts_at: "", ends_at: "", reason: "" }}
      save={booked ? "Close and cancel the bookings" : "Close it"}
      tone="danger"
      onClose={onClose}
      onSave={async (values) => {
        const at = `${values.starts_at} ${values.ends_at}`;
        try {
          await call(
            api.POST("/places/{placeId}/closures", {
              params: { path: { placeId: place.id } },
              body: {
                starts_at: new Date(values.starts_at).toISOString(),
                ends_at: new Date(values.ends_at).toISOString(),
                reason: values.reason,
                // Agreed to for exactly the time that was shown.
                cancel_bookings: booked?.at === at,
              },
            }),
          );
        } catch (error) {
          if (!(error instanceof ApiError) || error.code !== "BOOKED_TIMES") throw error;
          setBooked({ message: error.message, at });
          return;
        }
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="starts_at" type="datetime-local" label="From" />
          <Input form={form} name="ends_at" type="datetime-local" label="Until" />
          <Input
            form={form}
            name="reason"
            label="Reason"
            hint="Everyone can read it, such as: Painting."
          />
          {booked && (
            <Notice tone="warning">
              {booked.message} Everyone who booked is told and pays nothing.
            </Notice>
          )}
        </>
      )}
    </FormDialog>
  );
}
