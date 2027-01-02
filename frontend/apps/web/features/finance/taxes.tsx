"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Panel, Section } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Book, type Tax } from "@/lib/api/client";
import { chosen, share, text } from "@/lib/forms";
import { formatShare } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { useAccounts } from "./data";

export function useTaxes(bookId: string, enabled = true) {
  return useQuery({
    enabled,
    queryKey: ["taxes", bookId],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/taxes", { params: { path: { bookId } } }))).data,
  });
}

type Finish = (message: string) => Promise<unknown>;

export function Taxes({ book, onDone }: { book: Book; onDone: Finish }) {
  const { may } = useCurrent();
  const manages = may("finance.account.manage");
  const taxes = useTaxes(book.id);
  const { open, show, close } = useDialogs<{ name: "tax"; tax?: Tax }>();
  return (
    <Section
      title={t("Taxes")}
      action={
        manages && (
          <Button onClick={() => show({ name: "tax" })}>
            <Plus aria-hidden />
            {t("Add a tax")}
          </Button>
        )
      }
    >
      <Loaded query={taxes}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t(
                  "No tax is used. Ask your tax adviser whether the society has to charge one on its bills, or keep one back when it pays vendors, and at which rate.",
                )}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((tax) => (
                  <li
                    key={tax.id}
                    className="flex flex-wrap items-start justify-between gap-x-6 px-4 py-3"
                  >
                    <div>
                      <p className="flex flex-wrap items-center gap-x-3">
                        <span className="font-semibold">
                          {tax.name}, {formatShare(tax.rate_basis_points)}
                        </span>
                        {tax.status === "closed" && <Badge>{t("Not used any more")}</Badge>}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {t("{kind}. Goes to {account_name}. Confirmed by: {basis}", {
                          kind: taxKinds[tax.kind],
                          account_name: accountName(tax.account_name),
                          basis: tax.basis,
                        })}
                      </p>
                    </div>
                    {manages && (
                      <Button variant="quiet" onClick={() => show({ name: "tax", tax })}>
                        {t("Edit")}
                        <span className="sr-only"> {tax.name}</span>
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
      {open && (
        <TaxForm
          book={book}
          tax={open.tax}
          onClose={close}
          onDone={(message) => {
            close();
            return onDone(message);
          }}
        />
      )}
    </Section>
  );
}

const taxKinds = {
  get added() {
    return t("Added to bills");
  },
  get withheld() {
    return t("Kept back when a vendor is paid");
  },
} as const;

const taxForm = z.object({
  name: text(60),
  kind: z.enum(codesOf(taxKinds)),
  rate_basis_points: share.refine((points): points is number => points !== null, {
    error: () => t("Enter a percentage from 0.01 to 100."),
  }),
  account_id: chosen(say("Choose an account.")),
  basis: text(300),
  status: z.enum(["active", "closed"]),
});

function TaxForm({
  book,
  tax,
  onClose,
  onDone,
}: {
  book: Book;
  tax?: Tax;
  onClose: () => void;
  onDone: Finish;
}) {
  const accounts = useAccounts(book.id);
  if (!accounts.data) return null;
  return (
    <FormDialog
      title={tax ? t("Edit {name}", { name: tax.name }) : t("Add a tax")}
      schema={taxForm}
      defaults={{
        name: tax?.name ?? "",
        kind: tax?.kind ?? "added",
        rate_basis_points: tax ? String(tax.rate_basis_points / 100) : "",
        account_id: tax?.account_id ?? "",
        basis: tax?.basis ?? "",
        status: tax?.status ?? "active",
      }}
      save={tax ? t("Save changes") : t("Add tax")}
      onClose={onClose}
      onSave={async ({ status, kind, ...values }) => {
        if (tax) {
          await call(
            api.PATCH("/taxes/{taxId}", {
              params: { path: { taxId: tax.id } },
              body: { ...values, status, version: tax.version },
            }),
          );
        } else {
          await call(
            api.POST("/books/{bookId}/taxes", {
              params: { path: { bookId: book.id } },
              body: { ...values, kind },
            }),
          );
        }
        await onDone(
          tax ? t("The tax was changed.") : t("{name} was added.", { name: values.name }),
        );
      }}
    >
      {(form) => (
        <>
          {!tax && <Select form={form} name="kind" label={t("Kind")} options={choices(taxKinds)} />}
          <Input
            form={form}
            name="name"
            label={t("Name")}
            hint={
              form.watch("kind") === "added"
                ? t("As it should stand on the bill, such as GST.")
                : t("Such as: TDS on contractors.")
            }
          />
          <Input
            form={form}
            name="rate_basis_points"
            inputMode="decimal"
            label={t("Rate in percent")}
          />
          <Select
            form={form}
            name="account_id"
            label={t("Goes to")}
            empty={t("Choose an account")}
            options={accounts.data
              .filter(
                (account) =>
                  account.type === "liability" && account.status === "active" && !account.purpose,
              )
              .map((account) => [account.id, accountName(account.name)])}
          />
          <TextArea
            form={form}
            name="basis"
            label={t("Who confirmed it")}
            hint={t(
              "CommunityOS does not know the tax rules. Such as: Our accountant, letter of 3 April.",
            )}
            rows={2}
          />
          {tax && (
            <Select
              form={form}
              name="status"
              label={t("Status")}
              options={[
                ["active", t("In use")],
                ["closed", t("Not used any more")],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
