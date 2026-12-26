"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Facts,
  FormError,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { api, call, errorMessage, type ClubBooking } from "@/lib/api/client";
import { optionalText, wholeNumber } from "@/lib/forms";
import { formatDateTime, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { formatSpan, formatTime } from "./booking-list";
import { useArrive } from "./desk";
import { InClub, useMayIn } from "./frame";
import { History } from "./membership";
import { bookingStates } from "./words";

export function BookingDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "cancel" }>();
  const params = { path: { bookingId: id } };
  const query = useQuery({
    queryKey: ["club-booking", id],
    queryFn: async () => (await call(api.GET("/bookings/{bookingId}", { params }))).data,
  });
  const mayIn = useMayIn(query.data);
  const arrive = useArrive();
  const take = useMutation({
    mutationFn: () => call(api.POST("/bookings/{bookingId}/take-place", { params })),
    onSuccess: () => finish(t("The place is booked.")),
  });
  return (
    <Loaded query={query}>
      {(b) => {
        const checks = mayIn("club.booking.checkin") && ["booked", "arrived"].includes(b.status);
        const money = (minor: number) => formatMoney(minor, b.currency);
        return (
          <InClub id={b.club_id}>
            {() => (
              <>
                <PageHeader
                  title={b.what}
                  intro={formatSpan(b.starts_at, b.ends_at)}
                  action={
                    b.cancellable &&
                    !me.context.read_only && (
                      <Button onClick={() => show({ name: "cancel" })}>
                        {b.status === "waiting"
                          ? t("Leave the waiting list")
                          : t("Cancel this booking")}
                      </Button>
                    )
                  }
                />
                <Done message={done} />
                <div className="space-y-10">
                  {b.status === "waiting" && (
                    <Notice tone={b.place_free ? "warning" : "info"}>
                      <p>
                        {b.place_free
                          ? t("There is a free place now. Whoever takes it first gets it.")
                          : t(
                              "Everything is taken at the moment. You get a message when there is a place for you.",
                            )}
                      </p>
                      <FormError message={take.error ? errorMessage(take.error) : undefined} />
                      {b.place_free && !me.context.read_only && (
                        <Button
                          variant="primary"
                          className="mt-3"
                          busy={take.isPending}
                          onClick={() => take.mutate()}
                        >
                          {t("Take the place{price_minor}", {
                            price_minor:
                              b.price_minor > 0 &&
                              " " + t("for {price_minor}", { price_minor: money(b.price_minor) }),
                          })}
                        </Button>
                      )}
                    </Notice>
                  )}
                  <Panel className="space-y-5 p-6">
                    <Facts
                      items={[
                        [
                          t("Status"),
                          <Badge key="s" attention={["waiting", "missed"].includes(b.status)}>
                            {bookingStates[b.status]}
                          </Badge>,
                        ],
                        [
                          t("Booked for"),
                          <Link
                            key="m"
                            href={`/club-memberships/${b.membership_id}`}
                            className="link"
                          >
                            {b.name}
                          </Link>,
                        ],
                        ...((b.place ? [[t("Where"), b.place]] : []) as [string, string][]),
                        [t("Price"), b.price_minor === 0 ? t("Free") : money(b.price_minor)],
                      ]}
                    />
                    {(b.bill_id || b.event_id) && (
                      <p className="flex flex-wrap gap-x-6 gap-y-2">
                        {b.bill_id && (
                          <Link href={`/club-bills/${b.bill_id}`} className="link">
                            {b.open_minor > 0
                              ? t("Bill, {open_minor} to pay", { open_minor: money(b.open_minor) })
                              : t("Bill, settled")}
                          </Link>
                        )}
                        {b.event_id && (
                          <Link href={`/club-events/${b.event_id}`} className="link">
                            {t("About {what}", { what: b.what })}
                          </Link>
                        )}
                      </p>
                    )}
                  </Panel>
                  <Section
                    title={t("Who comes")}
                    action={
                      checks &&
                      b.arrived < b.people && (
                        <Button
                          variant="primary"
                          busy={arrive.isPending}
                          onClick={() => arrive.mutate({ id })}
                        >
                          {b.arrived > 0 ? t("The rest arrived") : t("All arrived")}
                        </Button>
                      )
                    }
                  >
                    <FormError message={arrive.error ? errorMessage(arrive.error) : undefined} />
                    <Panel>
                      <ul className="divide-y divide-border">
                        {b.attendees.map((person) => (
                          <li
                            key={person.position}
                            className="flex min-h-14 flex-wrap items-center justify-between gap-x-6 px-4 py-2 sm:px-6"
                          >
                            <span>
                              <span className="font-medium">{person.name}</span>
                              {person.guest && (
                                <span className="text-muted-foreground">{t(", guest")}</span>
                              )}
                            </span>
                            {person.arrived_at ? (
                              <span className="text-muted-foreground">
                                {t("Arrived at {arrived_at}", {
                                  arrived_at: formatTime(person.arrived_at),
                                })}
                              </span>
                            ) : (
                              checks &&
                              b.people > 1 && (
                                <Button
                                  variant="quiet"
                                  onClick={() =>
                                    arrive.mutate({ id, positions: [person.position] })
                                  }
                                >
                                  {t("Arrived")}
                                  <span className="sr-only">: {person.name}</span>
                                </Button>
                              )
                            )}
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                  <History rows={b.history} />
                </div>
                {open && (
                  <Cancel
                    b={b}
                    approves={mayIn("club.booking.approve")}
                    onClose={close}
                    onDone={finish}
                  />
                )}
              </>
            )}
          </InClub>
        );
      }}
    </Loaded>
  );
}

/** What comes off the bill if it is cancelled now. */
function refund(b: ClubBooking): string {
  if (b.price_minor === 0) return t("There is nothing to pay for it.");
  if (b.refund_percent === 100) return t("Nothing has to be paid for it.");
  if (b.refund_percent === 0) return t("It is too late for a refund, so the full price stays.");
  const until = new Date(Date.parse(b.starts_at) - b.rules.part_refund_hours * 3_600_000);
  return t("{refund_percent}% is taken off the bill if you cancel before {value}.", {
    refund_percent: b.refund_percent,
    value: formatDateTime(until.toISOString()),
  });
}

function Cancel({
  b,
  approves,
  onClose,
  onDone,
}: {
  b: ClubBooking;
  /** Staff who can decide how much is taken off. */
  approves: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const send = async (body: { reason?: string | null; refund_percent?: number }) => {
    await call(
      api.POST("/bookings/{bookingId}/cancel", { params: { path: { bookingId: b.id } }, body }),
    );
    await onDone(
      b.status === "waiting"
        ? t("The booking left the waiting list.")
        : t("The booking was cancelled."),
    );
  };
  if (b.status === "waiting" || !approves || b.price_minor === 0) {
    return (
      <ActionDialog
        title={
          b.status === "waiting"
            ? t("Leave the waiting list?")
            : t("Cancel {what}?", { what: b.what })
        }
        confirm={b.status === "waiting" ? t("Leave the list") : t("Cancel the booking")}
        onClose={onClose}
        onSave={() => send({})}
      >
        <p>{b.status === "waiting" ? t("You can join it again at the end.") : refund(b)}</p>
        {b.bill_id && b.refund_percent > 0 && (
          <p>{t("What was already paid is paid back by the club.")}</p>
        )}
      </ActionDialog>
    );
  }
  return (
    <FormDialog
      title={t("Cancel {what}?", { what: b.what })}
      schema={cancelForm.refine(
        (values) => values.refund_percent === b.refund_percent || values.reason,
        { path: ["reason"], message: t("Say why this differs from the rules.") },
      )}
      defaults={{ refund_percent: String(b.refund_percent), reason: "" }}
      save={t("Cancel the booking")}
      tone="danger"
      onClose={onClose}
      onSave={({ refund_percent, reason }) =>
        // Left as it is, the rules decide at the moment of the cancellation.
        send(refund_percent === b.refund_percent ? { reason } : { refund_percent, reason })
      }
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="refund_percent"
            inputMode="numeric"
            label={t("Percent taken off the bill")}
            hint={t("{refund_percent}% by the rules of the club at this moment.", {
              refund_percent: b.refund_percent,
            })}
          />
          <TextArea
            form={form}
            name="reason"
            label={t("Reason")}
            hint={t("Needed if you change the percentage. The member can read it.")}
            rows={3}
          />
        </>
      )}
    </FormDialog>
  );
}
const cancelForm = z.object({ refund_percent: wholeNumber(100), reason: optionalText(500) });
