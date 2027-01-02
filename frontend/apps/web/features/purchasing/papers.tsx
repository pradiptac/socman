"use client";

import { Plus } from "lucide-react";
import { useState } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, FormDialog, Input, Select } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import { Badge, Button, Empty, Notice, Panel, Section } from "@/components/ui";
import type {
  Download,
  NewVendorBankDetails,
  NewVendorDocument,
  VendorBankDetails,
  VendorDocument,
} from "@/lib/api/client";
import { optionalDay, text } from "@/lib/forms";
import { formatDate, formatDay, today } from "@/lib/format";
import { say, t } from "@/lib/language";

import { StateBadge } from "./frame";
import { bankStates, documentKinds } from "./words";

type Finish = (message: string) => Promise<unknown>;
type Answer = { data: { id: string } };

const kinds = Object.entries(documentKinds) as [VendorDocument["kind"], string][];

/** The papers of a vendor. Both sides use it, each with its own calls. */
export function Documents({
  documents,
  add,
  send,
  read,
  remove,
  onDone,
}: {
  documents: VendorDocument[];
  /** Missing for those who only look. */
  add?: (body: NewVendorDocument) => Promise<Answer>;
  send: (id: string, form: FormData) => Promise<unknown>;
  read: (id: string) => Promise<{ data: Download }>;
  remove?: (id: string) => Promise<unknown>;
  onDone: Finish;
}) {
  const [open, setOpen] = useState<
    { name: "add" } | { name: "file" | "remove"; document: Pick<VendorDocument, "id" | "title"> }
  >();
  const close = () => setOpen(undefined);
  const finish = (message: string, next?: typeof open) => {
    setOpen(next);
    return onDone(message);
  };
  return (
    <Section
      title={t("Documents")}
      action={
        add && (
          <Button onClick={() => setOpen({ name: "add" })}>
            <Plus aria-hidden />
            {t("Add a document")}
          </Button>
        )
      }
    >
      <Panel>
        {documents.length === 0 ? (
          <Empty>{t("No documents yet.")}</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {documents.map((document) => {
              const over = document.expires_on !== null && document.expires_on < today();
              return (
                <li
                  key={document.id}
                  className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
                >
                  <div>
                    <p className="font-medium">
                      {document.title} {over && <Badge attention>{t("No longer valid")}</Badge>}
                    </p>
                    <p className="text-sm text-muted-foreground">
                      {documentKinds[document.kind]}
                      {document.expires_on &&
                        t(", valid until {expires_on}", {
                          expires_on: formatDay(document.expires_on),
                        })}
                    </p>
                  </div>
                  <div className="flex flex-wrap gap-x-4">
                    {document.file_name ? (
                      <OpenFile
                        words={t("Download")}
                        about={document.title}
                        read={() => read(document.id)}
                      />
                    ) : (
                      add && (
                        <Button variant="quiet" onClick={() => setOpen({ name: "file", document })}>
                          {t("Add the file")}
                          <span className="sr-only">: {document.title}</span>
                        </Button>
                      )
                    )}
                    {remove && (
                      <Button variant="quiet" onClick={() => setOpen({ name: "remove", document })}>
                        {t("Remove")}
                        <span className="sr-only">: {document.title}</span>
                      </Button>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </Panel>
      {open?.name === "add" && add && (
        <FormDialog
          title={t("Add a document")}
          schema={z.object({
            kind: z.enum(["registration", "tax", "licence", "insurance", "other"]),
            title: text(120),
            expires_on: optionalDay,
          })}
          defaults={{ kind: "registration", title: "", expires_on: "" }}
          save={t("Next, choose the file")}
          onClose={close}
          onSave={async (body) => {
            const { data } = await add(body);
            await finish(t("The document was added."), {
              name: "file",
              document: { id: data.id, title: body.title },
            });
          }}
        >
          {(form) => (
            <>
              <Select form={form} name="kind" label={t("Kind")} options={kinds} />
              <Input form={form} name="title" label={t("Name")} />
              <Input
                form={form}
                name="expires_on"
                type="date"
                label={t("Valid until (optional)")}
                hint={t("Someone is reminded before that day.")}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "file" && (
        <FileDialog
          title={open.document.title}
          save={t("Add file")}
          onClose={close}
          onSend={async (form) => {
            await send(open.document.id, form);
            await finish(t("The file was added."));
          }}
        />
      )}
      {open?.name === "remove" && remove && (
        <ActionDialog
          title={t("Remove “{title}”?", { title: open.document.title })}
          confirm={t("Remove")}
          onClose={close}
          onSave={async () => {
            await remove(open.document.id);
            await finish(t("The document was removed."));
          }}
        >
          <p>{t("Its file goes as well.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}

export const accountNumber = z
  .string()
  .trim()
  .regex(
    /^[\dA-Za-z][\dA-Za-z -]{4,40}[\dA-Za-z]$/,
    say("Enter the account number as it is printed."),
  );

/** People type the number in groups or without them. */
const plain = (number: string) => number.replace(/[\s-]/g, "").toUpperCase();

/** Where a vendor is paid. Only the last digits of an account are ever shown again. */
export function BankAccounts({
  details,
  add,
  sendProof,
  decide,
  onDone,
}: {
  details: VendorBankDetails[];
  add?: (body: NewVendorBankDetails) => Promise<Answer>;
  sendProof: (id: string, form: FormData) => Promise<unknown>;
  /** What the side that pays does with new details. */
  decide?: (details: VendorBankDetails) => React.ReactNode;
  onDone: Finish;
}) {
  const [open, setOpen] = useState<{ name: "add" } | { name: "proof"; id: string }>();
  const close = () => setOpen(undefined);
  const waits = details.some((d) => d.status === "waiting");
  const shown = details.filter((d) => d.status === "waiting" || d.status === "approved");
  const earlier = details.length - shown.length;
  return (
    <Section
      title={t("Bank details")}
      action={
        add &&
        !waits && (
          <Button onClick={() => setOpen({ name: "add" })}>
            {shown.length > 0 ? t("Change bank details") : t("Add bank details")}
          </Button>
        )
      }
    >
      <Panel>
        {shown.length === 0 ? (
          <Empty>{t("No bank details in use, so nothing can be paid by bank transfer.")}</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {shown.map((d) => (
              <li key={d.id} className="space-y-2 px-4 py-3">
                <p>
                  <strong>
                    {t("{bank_name}, account ending in {ending}", {
                      bank_name: d.bank_name,
                      ending: d.ending,
                    })}
                  </strong>{" "}
                  <StateBadge state={bankStates[d.status]} />
                </p>
                <p className="text-sm text-muted-foreground">
                  {t("{holder}, {bank_code}. Entered {created_by}on {created_at}.", {
                    holder: d.holder,
                    bank_code: d.bank_code,
                    created_by: d.created_by && t("by {created_by} ", { created_by: d.created_by }),
                    created_at: formatDate(d.created_at),
                  })}
                </p>
                {d.status === "waiting" && !d.has_proof && (
                  <div>
                    <p>
                      {t("A proof is missing, such as a cancelled cheque or a letter of the bank.")}
                    </p>
                    {add && (
                      <Button variant="quiet" onClick={() => setOpen({ name: "proof", id: d.id })}>
                        {t("Add the proof")}
                      </Button>
                    )}
                  </div>
                )}
                {d.status === "waiting" && decide?.(d)}
              </li>
            ))}
          </ul>
        )}
      </Panel>
      {earlier > 0 && (
        <p className="mt-2 text-sm text-muted-foreground">
          {t("{value} no longer used.", {
            value:
              earlier === 1
                ? t("1 earlier entry is")
                : t("{earlier} earlier entries are", { earlier }),
          })}
        </p>
      )}
      {open?.name === "add" && add && (
        <FormDialog
          title={shown.length > 0 ? t("Change bank details") : t("Add bank details")}
          schema={z
            .object({
              holder: text(160),
              bank_name: text(120),
              bank_code: text(20),
              account_number: accountNumber,
              again: z.string(),
            })
            .refine((v) => plain(v.again) === plain(v.account_number), {
              path: ["again"],
              message: t("The two numbers are not the same."),
            })}
          defaults={{ holder: "", bank_name: "", bank_code: "", account_number: "", again: "" }}
          save={t("Next, add the proof")}
          onClose={close}
          onSave={async ({ holder, bank_name, bank_code, account_number }) => {
            const { data } = await add({ holder, bank_name, bank_code, account_number });
            setOpen({ name: "proof", id: data.id });
            await onDone(
              t("The bank details were saved. They count once someone has checked them."),
            );
          }}
        >
          {(form) => (
            <>
              <Notice>
                {t(
                  "Someone else checks new details against a proof. Until then, this vendor is not paid.",
                )}
              </Notice>
              <Input form={form} name="holder" label={t("Name on the account")} />
              <div className="grid items-end gap-4 sm:grid-cols-2">
                <Input form={form} name="bank_name" label={t("Bank")} />
                <Input
                  form={form}
                  name="bank_code"
                  label={t("Bank code")}
                  hint={t("Such as the IFSC.")}
                />
              </div>
              <Input form={form} name="account_number" label={t("Account number")} />
              <Input form={form} name="again" label={t("Account number again")} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "proof" && (
        <FileDialog
          title={t("Add a proof of the account")}
          save={t("Add file")}
          onClose={close}
          onSend={async (form) => {
            await sendProof(open.id, form);
            close();
            await onDone(t("The proof was added. Someone will check it."));
          }}
        />
      )}
    </Section>
  );
}
