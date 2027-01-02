"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  TextArea,
  Tick,
} from "@/components/forms";
import { Moment, Timeline } from "@/components/timeline";
import {
  Badge,
  Button,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { formatSpan } from "@/features/clubs/booking-list";
import { useBook } from "@/features/finance/data";
import { TakeDeposit } from "@/features/finance/deposits";
import { api, call, type PlaceBooking } from "@/lib/api/client";
import { minorUnits, optionalMoney, text } from "@/lib/forms";
import { formatDate, formatDateTime, formatMoney } from "@/lib/format";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { PlaceTabs } from "./tabs";
import { bookingStates, cancelRules } from "./words";

type Open = {
  name:
    | "approve"
    | "decline"
    | "cancel"
    | "cancel_for_home"
    | "lower_costs"
    | "deposit"
    | "came"
    | "away";
};

export function BookingDetails({ id }: { id: string }) {
  const { may, me } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { placeBookingId: id } };
  const query = useQuery({
    queryKey: ["place-booking", id],
    queryFn: async () => (await call(api.GET("/place-bookings/{placeBookingId}", { params }))).data,
  });
  return (
    <>
      <PlaceTabs />
      <Loaded query={query}>
        {(b) => {
          const money = (minor: number) => formatMoney(minor, b.currency);
          const can = (what: PlaceBooking["can"][0]) =>
            !me.context.read_only && b.can.includes(what);
          const live = b.status === "booked" || b.status === "requested";
          const takes =
            live &&
            b.deposit_minor > 0 &&
            b.deposit_held_minor === null &&
            may("finance.payment.record");
          return (
            <>
              <PageHeader
                title={b.place_name}
                intro={formatSpan(b.starts_at, b.ends_at)}
                action={
                  <div className="flex flex-wrap gap-3">
                    {(can("cancel") || can("cancel_for_home")) && (
                      <Button
                        onClick={() => show({ name: can("cancel") ? "cancel" : "cancel_for_home" })}
                      >
                        {t("Cancel this booking")}
                      </Button>
                    )}
                    {can("lower_costs") && (
                      <Button onClick={() => show({ name: "lower_costs" })}>
                        {t("Lower the costs")}
                      </Button>
                    )}
                    {can("mark_stayed_away") && (
                      <Button onClick={() => show({ name: "away" })}>
                        {t("They did not come")}
                      </Button>
                    )}
                    {can("mark_came") && (
                      <Button onClick={() => show({ name: "came" })}>{t("They came")}</Button>
                    )}
                    {can("decline") && (
                      <Button onClick={() => show({ name: "decline" })}>
                        {t("Do not accept")}
                      </Button>
                    )}
                    {can("approve") && (
                      <Button variant="primary" onClick={() => show({ name: "approve" })}>
                        {t("Confirm the booking")}
                      </Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {b.status === "requested" && !b.can.includes("approve") && (
                  <Notice>
                    {t("The office has to confirm it. The time is kept for you until then.")}
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <Facts
                    items={[
                      [
                        t("Status"),
                        <Badge key="s" attention={b.status === "requested"}>
                          {bookingStates[b.status]}
                        </Badge>,
                      ],
                      ...((b.came === null
                        ? []
                        : [[t("Did they come?"), b.came ? t("Came") : t("Did not come")]]) as [
                        string,
                        string,
                      ][]),
                      [t("Home"), b.unit_code],
                      [t("Booked by"), b.booked_by],
                      [t("People"), count(b.people, "person", "people")],
                      ...((b.purpose ? [[t("What for"), b.purpose]] : []) as [string, string][]),
                    ]}
                  />
                  {live && <p>{cancelRules(b, b.price_minor)}</p>}
                </Panel>
                {(b.price_minor > 0 || b.deposit_minor > 0) && (
                  <Section
                    title={t("What it costs")}
                    action={
                      takes && (
                        <Button onClick={() => show({ name: "deposit" })}>
                          {t("Record the deposit")}
                        </Button>
                      )
                    }
                  >
                    <Panel>
                      <ul className="divide-y divide-border">
                        {b.items.map((item) => (
                          <li
                            key={item.description + String(item.amount_minor)}
                            className="flex justify-between gap-6 px-4 py-3 sm:px-6"
                          >
                            <span>
                              {item.description}
                              {item.quantity > 1 && ` × ${item.quantity}`}
                            </span>
                            <span className="tabular-nums">{money(item.amount_minor)}</span>
                          </li>
                        ))}
                        <li className="flex justify-between gap-6 px-4 py-3 font-semibold sm:px-6">
                          <span>{live ? t("Price") : t("To pay")}</span>
                          <span className="tabular-nums">
                            {money(live ? b.price_minor : b.charge_minor)}
                          </span>
                        </li>
                      </ul>
                      <div className="space-y-1 border-t border-border px-4 py-3 text-sm sm:px-6">
                        {(live || b.charge_minor > 0) && b.price_minor > 0 && (
                          <p>
                            {b.invoice_id && b.invoice_label ? (
                              <Link href={`/bills/${b.invoice_id}`} className="link">
                                {t("On bill {number}", { number: b.invoice_label })}
                              </Link>
                            ) : b.billed ? (
                              t("It is on a bill of the home.")
                            ) : (
                              t("It goes on the next bill of the home.")
                            )}
                          </p>
                        )}
                        {b.deposit_minor > 0 && (live || b.deposit_held_minor !== null) && (
                          <p>
                            {b.deposit_held_minor === null
                              ? t("Deposit of {amount}: not paid yet. Pay it to the office.", {
                                  amount: money(b.deposit_minor),
                                })
                              : b.deposit_held_minor > 0
                                ? t("Deposit: the society holds {amount}.", {
                                    amount: money(b.deposit_held_minor),
                                  })
                                : t("Deposit: settled.")}{" "}
                            {b.deposit_id && (
                              <Link href={`/deposits/${b.deposit_id}`} className="link">
                                {t("Deposit {number}", { number: b.deposit_number })}
                              </Link>
                            )}
                          </p>
                        )}
                      </div>
                    </Panel>
                  </Section>
                )}
                {b.series.length > 0 && (
                  <Section title={t("Booked together")}>
                    <Panel>
                      <ul className="divide-y divide-border">
                        {b.series.map((x) => (
                          <li
                            key={x.id}
                            className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3 sm:px-6"
                          >
                            {x.id === id ? (
                              <span className="font-medium">
                                {formatDateTime(x.starts_at)} ({t("this one")})
                              </span>
                            ) : (
                              <Link href={`/place-bookings/${x.id}`} className="link">
                                {formatDateTime(x.starts_at)}
                              </Link>
                            )}
                            <span className="text-muted-foreground">{bookingStates[x.status]}</span>
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                )}
                {b.place_rules && (
                  <Section title={t("Rules")}>
                    <Panel className="p-6">
                      <Prose>{b.place_rules}</Prose>
                    </Panel>
                  </Section>
                )}
                <Section title={t("What happened")}>
                  <Panel>
                    <Timeline>
                      {b.steps.map((step) => (
                        <Moment
                          key={step.at + step.kind}
                          attention={step.kind === "requested" || step.kind === "stayed_away"}
                        >
                          <p className="font-medium">
                            {steps[step.kind]}
                            {!!step.kept_minor &&
                              `. ${t("{amount} has to be paid", { amount: money(step.kept_minor) })}`}
                          </p>
                          {step.reason && <p className="break-words">{step.reason}</p>}
                          <p className="text-sm text-muted-foreground">
                            {formatDateTime(step.at)}
                            {", "}
                            {step.by ?? t("nobody decided in time")}
                          </p>
                        </Moment>
                      ))}
                    </Timeline>
                  </Panel>
                </Section>
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Confirm the booking of {unit}?", { unit: b.unit_code })}
                  confirm={t("Confirm the booking")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/place-bookings/{placeBookingId}/approve", { params }));
                    await finish(t("The booking is confirmed."));
                  }}
                >
                  <p>{formatSpan(b.starts_at, b.ends_at)}</p>
                  {b.deposit_minor > 0 && b.deposit_held_minor === null && (
                    <p>{t("The deposit is not paid yet.")}</p>
                  )}
                </ActionDialog>
              )}
              {(open?.name === "came" || open?.name === "away") && (
                <ActionDialog
                  title={
                    open.name === "came"
                      ? t("Did {unit} come?", { unit: b.unit_code })
                      : t("Did {unit} not come?", { unit: b.unit_code })
                  }
                  confirm={open.name === "came" ? t("They came") : t("They did not come")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.POST("/place-bookings/{placeBookingId}/attendance", {
                        params,
                        body: { came: open.name === "came" },
                      }),
                    );
                    await finish(t("It was noted."));
                  }}
                >
                  <p>{formatSpan(b.starts_at, b.ends_at)}</p>
                  {open.name === "away" && (
                    <p>{t("The home gets a message, so that it can object.")}</p>
                  )}
                </ActionDialog>
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title={t("Turn down the booking of {unit}?", { unit: b.unit_code })}
                  confirm={t("Do not accept")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/place-bookings/{placeBookingId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish(t("The booking was turned down."));
                  }}
                />
              )}
              {(open?.name === "cancel" || open?.name === "cancel_for_home") && (
                <Cancel
                  b={b}
                  office={open.name === "cancel_for_home"}
                  onClose={close}
                  onDone={finish}
                />
              )}
              {open?.name === "lower_costs" && <Lower b={b} onClose={close} onDone={finish} />}
              {open?.name === "deposit" && <Deposit b={b} onClose={close} onDone={finish} />}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const steps: Record<PlaceBooking["steps"][0]["kind"], string> = {
  get requested() {
    return t("Asked for");
  },
  get booked() {
    return t("Booked");
  },
  get approved() {
    return t("Confirmed");
  },
  get declined() {
    return t("Not accepted");
  },
  get cancelled() {
    return t("Cancelled");
  },
  get lowered() {
    return t("Costs lowered");
  },
  get came() {
    return t("Came");
  },
  get stayed_away() {
    return t("Did not come");
  },
};

/** For a home that cancelled late, as long as it is on no bill. */
function Lower({
  b,
  onClose,
  onDone,
}: {
  b: PlaceBooking;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const form = z.object({ keep: optionalMoney(b.currency), reason: text(500) });
  return (
    <FormDialog
      title={t("Lower what {unit} has to pay?", { unit: b.unit_code })}
      schema={form}
      defaults={{ keep: "", reason: "" }}
      save={t("Lower the costs")}
      onClose={onClose}
      onSave={async ({ keep, reason }) => {
        await call(
          api.POST("/place-bookings/{placeBookingId}/cancel", {
            params: { path: { placeBookingId: b.id } },
            body: { later: false, reason, keep_minor: keep ?? 0 },
          }),
        );
        await onDone(t("The home was told that it pays less."));
      }}
    >
      {(fields) => (
        <>
          <p>
            {t("It cancelled late and has to pay {amount} now.", {
              amount: formatMoney(b.charge_minor, b.currency),
            })}
          </p>
          <Input
            form={fields}
            name="keep"
            inputMode="decimal"
            label={`${t("What the home still pays")} (${b.currency})`}
            hint={t("Empty if it pays nothing.")}
          />
          <TextArea
            form={fields}
            name="reason"
            label={t("Reason")}
            hint={t("The home can read it.")}
            rows={2}
          />
        </>
      )}
    </FormDialog>
  );
}

/** Taking money belongs to the books of the society, which not everyone here sees. */
function Deposit({
  b,
  onClose,
  onDone,
}: {
  b: PlaceBooking;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const book = useBook();
  if (!book.data) return null;
  return (
    <TakeDeposit
      book={book.data}
      booking={{
        id: b.id,
        unit: { id: b.unit_id, code: b.unit_code },
        purpose: `${b.place_name}, ${formatDate(b.starts_at)}`,
        amount_minor: b.deposit_minor,
      }}
      onClose={onClose}
      onDone={() => onDone(t("The deposit was recorded."))}
    />
  );
}

function Cancel({
  b,
  office,
  onClose,
  onDone,
}: {
  b: PlaceBooking;
  /** The office decides what is kept, and says why. */
  office: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const client = useQueryClient();
  const more = b.series.filter(
    (x) => x.starts_at > b.starts_at && (x.status === "booked" || x.status === "requested"),
  ).length;
  const form = z.object({
    later: z.boolean(),
    keep: optionalMoney(b.currency),
    reason: office ? text(500) : z.string().trim().max(500, t("This is too long.")),
  });
  const cost = (later: boolean) => (later ? b.series_cancel_costs_minor : b.cancel_costs_minor);
  return (
    <FormDialog
      title={t("Cancel {what}?", { what: b.place_name })}
      schema={form}
      defaults={{ later: false, keep: "", reason: "" }}
      save={t("Cancel the booking")}
      tone="danger"
      onClose={onClose}
      onSave={async ({ later, keep, reason }) => {
        try {
          await call(
            api.POST("/place-bookings/{placeBookingId}/cancel", {
              params: { path: { placeBookingId: b.id } },
              body: {
                later,
                reason: reason || null,
                keep_minor: office ? (keep ?? 0) : cost(later),
              },
            }),
          );
        } catch (error) {
          // It costs more by now, so that the dialog has to show the new amount.
          void client.invalidateQueries({ queryKey: ["place-booking", b.id] });
          throw error;
        }
        await onDone(t("The booking was cancelled."));
      }}
    >
      {(fields) => {
        const later = fields.watch("later");
        return (
          <>
            <p>{formatSpan(b.starts_at, b.ends_at)}</p>
            {more > 0 && (
              <Tick
                form={fields}
                name="later"
                label={t("Also the later ones that were booked together ({n})", { n: more })}
              />
            )}
            {office ? (
              <Input
                form={fields}
                name="keep"
                inputMode="decimal"
                label={`${t("What the home still pays")} (${b.currency})`}
                hint={
                  later && minorUnits(fields.watch("keep"), b.currency)
                    ? t("For each of the bookings.")
                    : t("Empty if it pays nothing. The price is {price}.", {
                        price: formatMoney(b.price_minor, b.currency),
                      })
                }
              />
            ) : (
              <p className="font-medium" aria-live="polite">
                {cost(later) > 0
                  ? t("It is late, so {amount} has to be paid all the same.", {
                      amount: formatMoney(cost(later), b.currency),
                    })
                  : t("Nothing has to be paid for it.")}
              </p>
            )}
            {!office && b.cancel_counts && (
              <Notice tone="warning">
                {t(
                  "This is a late cancelling. After {most} times your home cannot book for {days}. So far: {n}.",
                  {
                    most: b.cancel_counts.pause_after,
                    days: count(b.cancel_counts.pause_days, "day", "days"),
                    n: b.cancel_counts.so_far,
                  },
                )}
              </Notice>
            )}
            <TextArea
              form={fields}
              name="reason"
              label={office ? t("Reason") : t("Reason (optional)")}
              hint={office ? t("The home can read it.") : undefined}
              rows={2}
            />
          </>
        );
      }}
    </FormDialog>
  );
}
