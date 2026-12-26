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
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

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
      title="Taxes"
      action={
        manages && (
          <Button onClick={() => show({ name: "tax" })}>
            <Plus aria-hidden />
            Add a tax
          </Button>
        )
      }
    >
      <Loaded query={taxes}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                No tax is used. Ask your tax adviser whether the society has to charge one on its
                bills, or keep one back when it pays vendors, and at which rate.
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
                        {tax.status === "closed" && <Badge>Not used any more</Badge>}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {taxKinds[tax.kind]}. Goes to {tax.account_name}. Confirmed by: {tax.basis}
                      </p>
                    </div>
                    {manages && (
                      <Button variant="quiet" onClick={() => show({ name: "tax", tax })}>
                        Edit<span className="sr-only"> {tax.name}</span>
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
  added: "Added to bills",
  withheld: "Kept back when a vendor is paid",
} as const;

const taxForm = z.object({
  name: text(60),
  kind: z.enum(codesOf(taxKinds)),
  rate_basis_points: share.refine((points): points is number => points !== null, {
    message: "Enter a percentage from 0.01 to 100.",
  }),
  account_id: chosen("Choose an account."),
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
      title={tax ? `Edit ${tax.name}` : "Add a tax"}
      schema={taxForm}
      defaults={{
        name: tax?.name ?? "",
        kind: tax?.kind ?? "added",
        rate_basis_points: tax ? String(tax.rate_basis_points / 100) : "",
        account_id: tax?.account_id ?? "",
        basis: tax?.basis ?? "",
        status: tax?.status ?? "active",
      }}
      save={tax ? "Save changes" : "Add tax"}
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
        await onDone(tax ? "The tax was changed." : `${values.name} was added.`);
      }}
    >
      {(form) => (
        <>
          {!tax && <Select form={form} name="kind" label="Kind" options={choices(taxKinds)} />}
          <Input
            form={form}
            name="name"
            label="Name"
            hint={
              form.watch("kind") === "added"
                ? "As it should stand on the bill, such as GST."
                : "Such as: TDS on contractors."
            }
          />
          <Input form={form} name="rate_basis_points" inputMode="decimal" label="Rate in percent" />
          <Select
            form={form}
            name="account_id"
            label="Goes to"
            empty="Choose an account"
            options={accounts.data
              .filter(
                (account) =>
                  account.type === "liability" && account.status === "active" && !account.purpose,
              )
              .map((account) => [account.id, account.name])}
          />
          <TextArea
            form={form}
            name="basis"
            label="Who confirmed it"
            hint="CommunityOS does not know the tax rules. Such as: Our accountant, letter of 3 April."
            rows={2}
          />
          {tax && (
            <Select
              form={form}
              name="status"
              label="Status"
              options={[
                ["active", "In use"],
                ["closed", "Not used any more"],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
