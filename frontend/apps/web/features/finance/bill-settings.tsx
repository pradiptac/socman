"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Button, Facts, Loaded, Panel, Prose, Section } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type BillSettings, type Book } from "@/lib/api/client";
import { optionalMoney, optionalText } from "@/lib/forms";
import { formatMoney, typedMoney } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { useAccounts } from "./data";
import { Logo } from "./sheet";

type Finish = (message: string) => Promise<unknown>;

/** How the bills of a society are paid, prepared and laid out. */
export function BillSettingsSection({ book, onDone }: { book: Book; onDone: Finish }) {
  const { open, show, close } = useDialogs<{ name: "change" | "logo" | "no-logo" }>();
  const params = { path: { bookId: book.id } };
  const settings = useQuery({
    queryKey: ["bill-settings", book.id],
    queryFn: async () => (await call(api.GET("/books/{bookId}/bill-settings", { params }))).data,
  });
  const accounts = useAccounts(book.id);
  const done: Finish = (message) => {
    close();
    return onDone(message);
  };
  return (
    <Section
      title={t("Bills")}
      action={
        settings.data && (
          <>
            <Button onClick={() => show({ name: "logo" })}>
              {settings.data.has_logo ? t("Change the logo") : t("Add a logo")}
            </Button>
            <Button onClick={() => show({ name: "change" })}>{t("Change how bills work")}</Button>
          </>
        )
      }
    >
      <Loaded query={settings}>
        {(all) => {
          const income = accounts.data?.find((account) => account.id === all.move_account_id);
          const fee = (minor: number | null) =>
            minor === null ? t("Nothing") : formatMoney(minor, book.currency);
          return (
            <Panel className="space-y-5 p-6">
              <Facts
                items={[
                  [
                    t("UPI address"),
                    all.upi_id ? `${all.upi_id}, ${all.upi_name}` : t("Not entered"),
                  ],
                  [
                    t("Numbers of the bills"),
                    t("{prefix}1, {prefix2}2 and so on", {
                      prefix: all.prefix,
                      prefix2: all.prefix,
                    }),
                  ],
                  [
                    t("Monthly bills"),
                    all.auto_bill_day === null
                      ? t("Prepared by hand")
                      : t("Prepared on day {auto_bill_day} of each month", {
                          auto_bill_day: all.auto_bill_day,
                        }),
                  ],
                  [t("Charge for moving in"), fee(all.move_in_minor)],
                  [t("Charge for moving out"), fee(all.move_out_minor)],
                  ...(income ? [[t("Goes to"), income.name] as [string, string]] : []),
                ]}
              />
              {all.has_logo && (
                <div className="flex flex-wrap items-center gap-6">
                  <Logo bookId={book.id} />
                  <Button variant="quiet" onClick={() => show({ name: "no-logo" })}>
                    {t("Remove the logo")}
                  </Button>
                </div>
              )}
              {all.footer && (
                <div>
                  <h3 className="font-semibold">{t("At the foot of every bill")}</h3>
                  <Prose>{all.footer}</Prose>
                </div>
              )}
            </Panel>
          );
        }}
      </Loaded>
      {open?.name === "change" && settings.data && (
        <ChangeSettings book={book} settings={settings.data} onClose={close} onDone={done} />
      )}
      {open?.name === "logo" && (
        <FileDialog
          title={t("Logo on the bills")}
          save={t("Use this logo")}
          kind="photo"
          onClose={close}
          onSend={async (form) => {
            await call(
              api.PUT("/books/{bookId}/logo", {
                params,
                body: { file: "" }, // The type describes a file as text. The form is what is sent.
                bodySerializer: () => form,
              }),
            );
            await done(t("The logo stands on every bill from now on, also on earlier ones."));
          }}
        />
      )}
      {open?.name === "no-logo" && (
        <ActionDialog
          title={t("Remove the logo?")}
          confirm={t("Remove")}
          onClose={close}
          onSave={async () => {
            await call(api.DELETE("/books/{bookId}/logo", { params }));
            await done(t("The logo was removed."));
          }}
        >
          <p>{t("Bills then show only the registered name.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}

const lines = {
  get standard() {
    return t("The usual one");
  },
  get own() {
    return t("Our own");
  },
} as const;
/** Written out, because the form can show no colour before one was chosen. */
const firstColour = "#0f766e";

const prefix = z
  .string()
  .trim()
  .toUpperCase()
  .regex(
    /^([A-Z0-9][A-Z0-9/-]{0,11})?$/,
    say("Use up to 12 letters, digits, / or -, and begin with a letter or digit."),
  )
  .refine(
    (typed) => !/\d$/.test(typed),
    say("End it with a letter, / or -, so that the number stands apart."),
  );

const settingsForm = (currency: string) =>
  z
    .object({
      upi_id: optionalText(320),
      upi_name: optionalText(99),
      prefix,
      auto_bill_day: z.string().transform((day) => (day ? Number(day) : null)),
      move_in_minor: optionalMoney(currency).transform((minor) => minor || null),
      move_out_minor: optionalMoney(currency).transform((minor) => minor || null),
      move_account_id: z.string().transform((id) => id || null),
      line: z.enum(codesOf(lines)),
      colour: z.string(),
      footer: optionalText(500),
    })
    .refine((values) => !values.upi_id || values.upi_name, {
      path: ["upi_name"],
      message: t("Enter the name that the bank has for the address."),
    })
    .refine(
      (values) => !(values.move_in_minor || values.move_out_minor) || values.move_account_id,
      { path: ["move_account_id"], message: t("Choose which income this is.") },
    );

function ChangeSettings({
  book,
  settings,
  onClose,
  onDone,
}: {
  book: Book;
  settings: BillSettings;
  onClose: () => void;
  onDone: Finish;
}) {
  const accounts = useAccounts(book.id);
  if (!accounts.data) return null;
  const { currency } = book;
  const typed = (minor: number | null) => (minor === null ? "" : typedMoney(minor, currency));
  return (
    <FormDialog
      title={t("Change how bills work")}
      schema={settingsForm(currency)}
      defaults={{
        upi_id: settings.upi_id ?? "",
        upi_name: settings.upi_name ?? "",
        prefix: settings.prefix,
        auto_bill_day: settings.auto_bill_day === null ? "" : String(settings.auto_bill_day),
        move_in_minor: typed(settings.move_in_minor),
        move_out_minor: typed(settings.move_out_minor),
        move_account_id: settings.move_account_id ?? "",
        line: settings.colour ? "own" : "standard",
        colour: settings.colour ?? firstColour,
        footer: settings.footer ?? "",
      }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async ({ line, colour, upi_name, ...values }) => {
        await call(
          api.PUT("/books/{bookId}/bill-settings", {
            params: { path: { bookId: book.id } },
            body: {
              ...values,
              upi_name: values.upi_id ? upi_name : null,
              colour: line === "own" ? colour : null,
              version: settings.version,
            },
          }),
        );
        await onDone(t("The changes were saved."));
      }}
    >
      {(form) => {
        const charges = form.watch("move_in_minor").trim() || form.watch("move_out_minor").trim();
        return (
          <>
            {currency === "INR" && (
              <>
                <Input
                  form={form}
                  name="upi_id"
                  label={t("UPI address of the society (optional)")}
                  hint={t(
                    "Like society@bank. Every bill then shows a code to scan, and the money goes straight to this address. Everyone who approves corrections is told when it changes.",
                  )}
                  autoCapitalize="none"
                  spellCheck={false}
                />
                {form.watch("upi_id") && (
                  <Input
                    form={form}
                    name="upi_name"
                    label={t("Name that the bank has for it")}
                    hint={t("Owners compare it with what their app shows.")}
                  />
                )}
              </>
            )}
            <Input
              form={form}
              name="prefix"
              label={t("What stands before the number of a bill (optional)")}
              hint={t(
                "Such as LV/. It counts for bills that go out from now on. Those that were sent keep their number.",
              )}
              autoCapitalize="characters"
              spellCheck={false}
            />
            <Select
              form={form}
              name="auto_bill_day"
              label={t("Prepare the monthly bills")}
              hint={t(
                "The office still looks through them, and someone else approves them before they go out.",
              )}
              empty={t("By hand")}
              options={Array.from({ length: 28 }, (_, i) => [
                String(i + 1),
                t("On day {i} of each month", { i: i + 1 }),
              ])}
            />
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Input
                form={form}
                name="move_in_minor"
                inputMode="decimal"
                label={t("For moving in, {currency} (optional)", { currency })}
              />
              <Input
                form={form}
                name="move_out_minor"
                inputMode="decimal"
                label={t("For moving out, {currency} (optional)", { currency })}
              />
            </div>
            {charges && (
              <Select
                form={form}
                name="move_account_id"
                label={t("The charge for moving goes to")}
                empty={t("Choose one")}
                options={accounts.data
                  .filter((account) => account.status === "active" && account.type === "income")
                  .map((account) => [account.id, accountName(account.name)])}
              />
            )}
            <Select
              form={form}
              name="line"
              label={t("Colour on the bills")}
              options={choices(lines)}
            />
            {form.watch("line") === "own" && (
              <Input form={form} name="colour" type="color" label={t("Our colour")} />
            )}
            <TextArea
              form={form}
              name="footer"
              label={t("At the foot of every bill (optional)")}
              rows={3}
            />
          </>
        );
      }}
    </FormDialog>
  );
}
