"use client";

import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Button, PageHeader, Panel } from "@/components/ui";
import { api, call, type PurchasingPlace } from "@/lib/api/client";
import { optionalMoney, wholeNumber } from "@/lib/forms";
import { formatMoney, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { usePlaces } from "./data";
import { InPlace } from "./frame";

/** The limits, told as rules that a new member of the committee understands. */
export function PurchasingSettings() {
  const { may } = usePlaces();
  const { open, done, show, close, finish } = useDialogs<{ name: "edit" }>();
  return (
    <InPlace title={t("Purchasing settings")}>
      {(place) => {
        const { rules } = place;
        const money = (minor: number) => <strong>{formatMoney(minor, place.currency)}</strong>;
        const first = place.club_id ? t("one other person of the club") : t("the treasurer");
        const both = place.club_id
          ? t("two other people of the club")
          : t("the treasurer and then the president");
        return (
          <>
            <PageHeader
              title={t("Purchasing settings")}
              intro={t("Who approves what is bought, and how many prices are needed first.")}
              action={
                may("settings.manage") && (
                  <Button variant="primary" onClick={() => show({ name: "edit" })}>
                    {t("Change the limits")}
                  </Button>
                )
              }
            />
            <Done message={done} />
            <Panel className="max-w-3xl">
              <ul className="divide-y divide-border [&_li]:px-6 [&_li]:py-4">
                <li>
                  {tx("Up to {one_approval_minor}, {first} approves.", {
                    one_approval_minor: money(rules.one_approval_minor),
                    first,
                  })}
                </li>
                <li>
                  {tx("Up to {two_approvals_minor}, {both} approve.", {
                    two_approvals_minor: money(rules.two_approvals_minor),
                    both,
                  })}
                </li>
                <li>{t("Above that, they approve only with a resolution that was passed.")}</li>
                <li>
                  {tx(
                    "Above {quotations_above_minor}, {quotations_needed} vendors have to send a price. With fewer, whoever orders writes down why.",
                    {
                      quotations_above_minor: money(rules.quotations_above_minor),
                      quotations_needed: rules.quotations_needed,
                    },
                  )}
                </li>
                <li>{t("Nobody approves what they asked for or ordered themselves.")}</li>
              </ul>
            </Panel>
            <p className="mt-3 max-w-prose text-sm text-muted-foreground">
              {t(
                "The same limits count for contracts, and for bills without an order. New limits count for what is ordered from then on.",
              )}
            </p>
            {open && <Edit place={place} onClose={close} onDone={finish} />}
          </>
        );
      }}
    </InPlace>
  );
}

function Edit({
  place,
  onClose,
  onDone,
}: {
  place: PurchasingPlace;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const { rules, currency } = place;
  const limit = optionalMoney(currency).refine(
    (amount): amount is number => amount !== null,
    t("Enter an amount."),
  );
  return (
    <FormDialog
      title={t("Change the limits")}
      schema={z
        .object({
          one_approval_minor: limit,
          two_approvals_minor: limit,
          quotations_above_minor: limit,
          quotations_needed: wholeNumber(10).refine(
            (n) => n >= 2,
            t("Enter a number from 2 to 10."),
          ),
        })
        .refine((v) => v.two_approvals_minor >= v.one_approval_minor, {
          path: ["two_approvals_minor"],
          message: t("This cannot be less than the limit for one approval."),
        })}
      defaults={{
        one_approval_minor: typedMoney(rules.one_approval_minor, currency),
        two_approvals_minor: typedMoney(rules.two_approvals_minor, currency),
        quotations_above_minor: typedMoney(rules.quotations_above_minor, currency),
        quotations_needed: String(rules.quotations_needed),
      }}
      save={t("Save limits")}
      onClose={onClose}
      onSave={async (values) => {
        await call(
          api.PUT("/books/{bookId}/purchasing-rules", {
            params: { path: { bookId: place.book_id } },
            body: { ...values, version: rules.version },
          }),
        );
        await onDone(t("The limits were saved."));
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="one_approval_minor"
            inputMode="decimal"
            label={t("One approval is enough up to, in {currency}", { currency })}
          />
          <Input
            form={form}
            name="two_approvals_minor"
            inputMode="decimal"
            label={t("Two approvals are enough up to, in {currency}", { currency })}
            hint={t("Above it, a resolution is needed as well.")}
          />
          <Input
            form={form}
            name="quotations_above_minor"
            inputMode="decimal"
            label={t("Several prices are needed above, in {currency}", { currency })}
          />
          <Input
            form={form}
            name="quotations_needed"
            inputMode="numeric"
            label={t("How many prices")}
          />
        </>
      )}
    </FormDialog>
  );
}
