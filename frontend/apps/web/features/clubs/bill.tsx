"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog, Select, TextArea } from "@/components/forms";
import { Button, Loaded, Panel, Prose, Section } from "@/components/ui";
import { Amounts, PrintButton, Sheet } from "@/features/finance/sheet";
import { methods, paidBy } from "@/features/finance/words";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type ClubBill, type ClubBillEntry } from "@/lib/api/client";
import { chosen, day, money, optionalText, text } from "@/lib/forms";
import { formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";

import { useTills } from "./data";
import { InClub, useMayIn } from "./frame";
import { billState } from "./words";

type Open = { name: "payment" | "refund" | "credit" } | { name: "undo"; entry: ClubBillEntry };

export function ClubBillDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const query = useQuery({
    queryKey: ["club-bill", id],
    queryFn: async () =>
      (await call(api.GET("/club-bills/{clubBillId}", { params: { path: { clubBillId: id } } })))
        .data,
  });
  const mayIn = useMayIn(query.data);
  return (
    <Loaded query={query}>
      {(bill) => {
        const amount = (minor: number) => formatMoney(minor, bill.currency);
        const takes = mayIn("club.payment.record");
        const manages = mayIn("club.accounting.manage");
        const undoable = bill.entries.filter(
          (entry) => ["payment", "refund"].includes(entry.kind) && !entry.undone,
        );
        return (
          <InClub id={bill.club_id}>
            {() => (
              <>
                <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
                  {bill.membership_id ? (
                    <Link href={`/club-memberships/${bill.membership_id}`} className="link">
                      Membership of {bill.bill_to}
                    </Link>
                  ) : (
                    <span />
                  )}
                  <div className="flex flex-wrap gap-3">
                    <PrintButton />
                    {manages && bill.total_minor > 0 && (
                      <Button onClick={() => show({ name: "credit" })}>Take something off</Button>
                    )}
                    {takes && bill.owed_back_minor > 0 && (
                      <Button variant="primary" onClick={() => show({ name: "refund" })}>
                        Record money paid back
                      </Button>
                    )}
                    {takes && bill.open_minor > 0 && (
                      <Button variant="primary" onClick={() => show({ name: "payment" })}>
                        <Plus aria-hidden />
                        Record a payment
                      </Button>
                    )}
                  </div>
                </div>
                <div className="print:hidden">
                  <Done message={done} />
                </div>
                <Sheet
                  issuer={bill.issuer}
                  name={`Bill ${bill.number}`}
                  badge={billState(bill, today())}
                  facts={[
                    ...((bill.issuer.name === bill.club_name ? [] : [["Club", bill.club_name]]) as [
                      string,
                      string,
                    ][]),
                    ["For", bill.title],
                    [
                      "To",
                      bill.member_number
                        ? `${bill.bill_to}, member ${bill.member_number}`
                        : bill.bill_to,
                    ],
                    ["Date", formatDay(bill.issued_on)],
                    ["Pay by", formatDay(bill.due_on)],
                  ]}
                >
                  <Amounts
                    rows={[
                      ...bill.lines.map((line) => ({
                        label:
                          line.quantity > 1
                            ? `${line.quantity} × ${line.description}`
                            : line.description,
                        amount: amount(line.amount_minor),
                      })),
                      { label: "Total", amount: amount(bill.total_minor), strong: true },
                      ...bill.entries.map((entry) => ({
                        label: <Entry entry={entry} entries={bill.entries} />,
                        amount: amount(signed(entry, bill.entries)),
                      })),
                      ...(bill.owed_back_minor > 0
                        ? [
                            {
                              label: "The club pays back",
                              amount: amount(bill.owed_back_minor),
                              strong: true as const,
                            },
                          ]
                        : [
                            {
                              label: "Left to pay",
                              amount: amount(bill.open_minor),
                              strong: true as const,
                            },
                          ]),
                    ]}
                  />
                  {bill.open_minor > 0 && bill.payment_details && (
                    <div className="mt-8">
                      <h2 className="mb-1 text-lg">How to pay</h2>
                      <Prose>{bill.payment_details}</Prose>
                    </div>
                  )}
                </Sheet>
                {manages && undoable.length > 0 && (
                  <div className="mt-8 max-w-3xl print:hidden">
                    <Section title="Entered by mistake?">
                      <Panel>
                        <ul className="divide-y divide-border">
                          {undoable.map((entry) => (
                            <li
                              key={entry.id}
                              className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2 sm:px-6"
                            >
                              <span>
                                <span className="font-medium">{entryName(entry)}</span>
                                <span className="block text-sm text-muted-foreground">
                                  {[
                                    `${amount(entry.amount_minor)} on ${formatDay(entry.happened_on)}`,
                                    entry.money_account,
                                    entry.reference,
                                    `entered by ${entry.recorded_by}`,
                                  ]
                                    .filter(Boolean)
                                    .join(", ")}
                                </span>
                              </span>
                              <Button variant="quiet" onClick={() => show({ name: "undo", entry })}>
                                Undo<span className="sr-only"> {entryName(entry)}</span>
                              </Button>
                            </li>
                          ))}
                        </ul>
                      </Panel>
                    </Section>
                  </div>
                )}
                {(open?.name === "payment" || open?.name === "refund") && (
                  <MoveMoney
                    bill={bill}
                    back={open.name === "refund"}
                    onClose={close}
                    onDone={finish}
                  />
                )}
                {open?.name === "credit" && (
                  <FormDialog
                    title={`Take something off bill ${bill.number}`}
                    schema={z.object({ amount_minor: money(bill.currency), reason: text(500) })}
                    defaults={{ amount_minor: "", reason: "" }}
                    save="Take it off"
                    tone="danger"
                    onClose={close}
                    onSave={async (body, key) => {
                      await call(
                        api.POST("/club-bills/{clubBillId}/credits", {
                          params: { path: { clubBillId: id }, header: { "Idempotency-Key": key } },
                          body,
                        }),
                      );
                      await finish(`${amount(body.amount_minor)} was taken off the bill.`);
                    }}
                  >
                    {(form) => (
                      <>
                        <p>
                          What was paid too much then is money that the club owes. The member can
                          read the reason.
                        </p>
                        <Input
                          form={form}
                          name="amount_minor"
                          inputMode="decimal"
                          label={`Amount in ${bill.currency}`}
                        />
                        <TextArea form={form} name="reason" label="Reason" rows={3} />
                      </>
                    )}
                  </FormDialog>
                )}
                {open?.name === "undo" && (
                  <ReasonDialog
                    title={`Undo ${entryName(open.entry).toLowerCase()}?`}
                    confirm="Undo it"
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-bill-entries/{clubBillEntryId}/undo", {
                          params: { path: { clubBillEntryId: open.entry.id } },
                          body: { reason },
                        }),
                      );
                      await finish(`${entryName(open.entry)} was undone.`);
                    }}
                  >
                    <p>
                      Both the payment and its undoing stay in the books. Enter the right one after
                      this.
                    </p>
                  </ReasonDialog>
                )}
              </>
            )}
          </InClub>
        );
      }}
    </Loaded>
  );
}

const entryName = (entry: ClubBillEntry) =>
  entry.kind === "payment"
    ? `Receipt ${entry.number}`
    : { refund: "Paid back", credit: "Taken off", undo: "Undone" }[entry.kind];

function Entry({ entry, entries }: { entry: ClubBillEntry; entries: ClubBillEntry[] }) {
  const undone = entries.find((other) => other.id === entry.undoes_id);
  return (
    <>
      {[
        undone ? `${entryName(undone)} undone` : entryName(entry),
        entry.method && paidBy(entry.method as keyof typeof methods),
      ]
        .filter(Boolean)
        .join(", ")}{" "}
      on {formatDay(entry.happened_on)}
      {entry.reason && <span className="block text-sm text-muted-foreground">{entry.reason}</span>}
    </>
  );
}

/** What an entry does to what the member still has to pay. */
function signed(entry: ClubBillEntry, entries: ClubBillEntry[]): number {
  const undone = entries.find((other) => other.id === entry.undoes_id);
  if (undone) return -signed(undone, entries);
  return entry.kind === "refund" ? entry.amount_minor : -entry.amount_minor;
}

function MoveMoney({
  bill,
  back,
  onClose,
  onDone,
}: {
  bill: ClubBill;
  /** Money that goes back to the member. */
  back: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const tills = useTills(bill.club_id);
  if (!tills.data) return null;
  const { currency } = bill;
  // Cash goes into a cash box and everything else through a bank, which leaves one choice in most clubs.
  const usual = (method: string) => {
    const fitting = tills.data.filter((till) => (till.kind === "cash") === (method === "cash"));
    return fitting.length === 1 ? fitting[0]!.id : "";
  };
  return (
    <FormDialog
      title={back ? "Record money paid back" : "Record a payment"}
      schema={z
        .object({
          amount_minor: money(currency),
          happened_on: day,
          method: z.enum(codesOf(methods), "Choose how it was paid."),
          money_account_id: chosen("Choose one."),
          reference: optionalText(80),
        })
        .refine((values) => values.method !== "cheque" || values.reference, {
          path: ["reference"],
          message: "Enter the number of the cheque.",
        })}
      defaults={{
        amount_minor: typedMoney(back ? bill.owed_back_minor : bill.open_minor, currency),
        happened_on: today(),
        method: "cash",
        money_account_id: usual("cash"),
        reference: "",
      }}
      save={back ? "Record it" : "Record payment"}
      onClose={onClose}
      onSave={async (body, key) => {
        const params = { path: { clubBillId: bill.id }, header: { "Idempotency-Key": key } };
        await call(
          back
            ? api.POST("/club-bills/{clubBillId}/refunds", { params, body })
            : api.POST("/club-bills/{clubBillId}/payments", { params, body }),
        );
        const amount = formatMoney(body.amount_minor, currency);
        await onDone(back ? `${amount} was paid back.` : `${amount} was paid.`);
      }}
    >
      {(form) => (
        <>
          {tills.data.length === 0 && (
            <p>
              The club has no bank account or cash box in its accounts yet. Its accountant adds it.
            </p>
          )}
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={`Amount in ${currency}`}
            />
            <Input form={form} name="happened_on" type="date" label="Day" />
            <Select
              form={form}
              name="method"
              label="How"
              options={choices(methods)}
              onPick={(method) => form.setValue("money_account_id", usual(method))}
            />
            <Select
              form={form}
              name="money_account_id"
              label={back ? "Taken from" : "Goes into"}
              empty="Choose one"
              options={tills.data.map((till) => [till.id, till.name])}
            />
          </div>
          <Input
            form={form}
            name="reference"
            label={form.watch("method") === "cheque" ? "Cheque number" : "Reference (optional)"}
          />
        </>
      )}
    </FormDialog>
  );
}
