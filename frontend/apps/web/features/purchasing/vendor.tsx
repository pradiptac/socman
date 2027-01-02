"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, ReasonDialog } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import {
  api,
  call,
  type Vendor,
  type VendorBankDetails,
  type VendorContact,
} from "@/lib/api/client";
import { optionalEmail, optionalText, text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { BillTable } from "./bills";
import { usePlaces, useVendorBills } from "./data";
import { Back, PurchasingTabs, StateBadge } from "./frame";
import { accountNumber, BankAccounts, Documents } from "./papers";
import { VendorForm } from "./vendors";
import { vendorStates } from "./words";

type Open =
  | { name: "edit" | "approve" | "decline" | "block" | "unblock" | "contact" }
  | { name: "invite" | "remove"; contact: VendorContact }
  | { name: "approve-bank" | "decline-bank" | "withdraw-bank"; bank: VendorBankDetails };

export function VendorDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { vendorId: id } };
  const query = useQuery({
    queryKey: ["vendor", id],
    queryFn: async () => (await call(api.GET("/vendors/{vendorId}", { params }))).data,
  });
  const { may, can } = usePlaces(query.data?.book_id);
  const manages = may("vendor.manage");
  const approves = may("vendor.approve");
  return (
    <>
      <PurchasingTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(vendor) => (
          <>
            <Back href="/purchasing/vendors">{t("All vendors")}</Back>
            <PageHeader
              title={vendor.name}
              intro={vendor.supplies}
              action={
                <div className="flex flex-wrap gap-3">
                  {manages && <Button onClick={() => show({ name: "edit" })}>{t("Edit")}</Button>}
                  {approves && vendor.status === "approved" && (
                    <Button onClick={() => show({ name: "block" })}>{t("Block")}</Button>
                  )}
                  {approves && vendor.status === "blocked" && (
                    <Button onClick={() => show({ name: "unblock" })}>{t("Allow again")}</Button>
                  )}
                  {vendor.can_decide && (
                    <>
                      <Button onClick={() => show({ name: "decline" })}>
                        {t("Do not approve")}
                      </Button>
                      <Button variant="primary" onClick={() => show({ name: "approve" })}>
                        {t("Approve")}
                      </Button>
                    </>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-8">
              {vendor.status === "new" && approves && !vendor.can_decide && (
                <Notice>{t("You added this vendor, so someone else has to approve it.")}</Notice>
              )}
              <About vendor={vendor} />
              <BankAccounts
                details={vendor.bank_details}
                add={
                  manages && vendor.status !== "declined" && vendor.status !== "blocked"
                    ? (body) => call(api.POST("/vendors/{vendorId}/bank-details", { params, body }))
                    : undefined
                }
                sendProof={(bankDetailsId, form) =>
                  call(
                    api.POST("/vendor-bank-details/{bankDetailsId}/proof", {
                      params: { path: { bankDetailsId } },
                      body: { file: "" }, // The form is what is sent.
                      bodySerializer: () => form,
                    }),
                  )
                }
                decide={(bank) => (
                  <BankDecision
                    bank={bank}
                    approves={approves}
                    manages={manages}
                    show={(name) => show({ name, bank })}
                  />
                )}
                onDone={finish}
              />
              <Documents
                documents={vendor.documents}
                add={
                  manages
                    ? (body) => call(api.POST("/vendors/{vendorId}/documents", { params, body }))
                    : undefined
                }
                send={(documentId, form) =>
                  call(
                    api.POST("/vendor-documents/{documentId}/file", {
                      params: { path: { documentId } },
                      body: { file: "" },
                      bodySerializer: () => form,
                    }),
                  )
                }
                read={(documentId) =>
                  call(
                    api.GET("/vendor-documents/{documentId}/file", {
                      params: { path: { documentId } },
                    }),
                  )
                }
                remove={
                  manages
                    ? (documentId) =>
                        call(
                          api.DELETE("/vendor-documents/{documentId}", {
                            params: { path: { documentId } },
                          }),
                        )
                    : undefined
                }
                onDone={finish}
              />
              <Contacts
                contacts={vendor.contacts}
                invites={vendor.status === "approved" || vendor.status === "new"}
                show={manages ? show : undefined}
              />
              {can("vendor.view") && <VendorBills vendor={vendor} />}
            </div>
            <Dialogs vendor={vendor} open={open} close={close} finish={finish} />
          </>
        )}
      </Loaded>
    </>
  );
}

function VendorBills({ vendor }: { vendor: Vendor }) {
  const bills = useVendorBills(vendor.book_id, { vendor_id: vendor.id });
  return (
    <Section title={t("Bills")}>
      <Loaded query={bills}>
        {(rows) => (
          <BillTable
            rows={rows}
            currency={vendor.currency}
            empty={t("No bill from this vendor yet.")}
          />
        )}
      </Loaded>
    </Section>
  );
}

function About({ vendor }: { vendor: Vendor }) {
  const { performance: did } = vendor;
  const decided = vendor.decisions.find((decision) => decision.status !== "pending");
  const facts: [string, ReactNode][] = [
    [t("Email"), vendor.email ?? t("Not recorded")],
    [t("Phone"), vendor.phone ?? t("Not recorded")],
    [t("Tax number"), vendor.tax_number ?? t("Not recorded")],
    [t("Added by"), vendor.created_by ?? t("Someone")],
  ];
  if (decided?.status === "approved") {
    facts.push([
      t("Approved by"),
      `${decided.decided_by}, ${decided.decided_at ? formatDateTime(decided.decided_at) : ""}`,
    ]);
  }
  return (
    <Panel className="space-y-5 p-6">
      <p>
        <StateBadge state={vendorStates[vendor.status]} />
      </p>
      {vendor.reason && <Prose>{vendor.reason}</Prose>}
      <Facts items={facts} />
      {vendor.address && <Prose>{vendor.address}</Prose>}
      {vendor.note && <Prose>{vendor.note}</Prose>}
      {(did.orders_received > 0 || did.asked > 0) && (
        <Facts
          items={[
            [t("Orders delivered"), did.orders_received],
            [
              t("On time"),
              did.orders_received > 0
                ? t("{on_time} of {orders_received}", {
                    on_time: did.on_time,
                    orders_received: did.orders_received,
                  })
                : t("None yet"),
            ],
            [
              t("Rating"),
              did.average_rating === null
                ? t("None yet")
                : t("{value} of 5, from {value2}", {
                    value: did.average_rating.toFixed(1),
                    value2:
                      did.ratings === 1
                        ? t("1 order")
                        : t("{ratings} orders", { ratings: did.ratings }),
                  }),
            ],
            [
              t("Prices sent"),
              did.asked > 0
                ? t("{quoted} of {asked} asked", { quoted: did.quoted, asked: did.asked })
                : t("Never asked"),
            ],
          ]}
        />
      )}
    </Panel>
  );
}

function BankDecision({
  bank,
  approves,
  manages,
  show,
}: {
  bank: VendorBankDetails;
  approves: boolean;
  manages: boolean;
  show: (name: "approve-bank" | "decline-bank" | "withdraw-bank") => void;
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      {bank.has_proof && approves && (
        <OpenFile
          words={t("Open the proof")}
          read={() =>
            call(
              api.GET("/vendor-bank-details/{bankDetailsId}/proof", {
                params: { path: { bankDetailsId: bank.id } },
              }),
            )
          }
        />
      )}
      {bank.can_decide && (
        <>
          {bank.has_proof && (
            <Button onClick={() => show("approve-bank")}>{t("Approve these details")}</Button>
          )}
          <Button onClick={() => show("decline-bank")}>{t("Do not approve them")}</Button>
        </>
      )}
      {manages && !bank.can_decide && (
        <Button variant="quiet" onClick={() => show("withdraw-bank")}>
          {t("Take them back")}
        </Button>
      )}
    </div>
  );
}

const logins: Record<VendorContact["login"], string> = {
  get none() {
    return t("No login");
  },
  get invited() {
    return t("Invited");
  },
  get active() {
    return t("Has a login");
  },
};

function Contacts({
  contacts,
  invites,
  show,
}: {
  contacts: VendorContact[];
  invites: boolean;
  show?: (open: Open) => void;
}) {
  return (
    <Section
      title={t("People")}
      action={
        show && (
          <Button onClick={() => show({ name: "contact" })}>
            <Plus aria-hidden />
            {t("Add a person")}
          </Button>
        )
      }
    >
      <Panel>
        {contacts.length === 0 ? (
          <Empty>
            {t(
              "Nobody yet. People of the vendor who get a login send prices and bills themselves.",
            )}
          </Empty>
        ) : (
          <ul className="divide-y divide-border">
            {contacts.map((contact) => (
              <li
                key={contact.id}
                className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
              >
                <div>
                  <p className="font-medium">
                    {contact.name} <Badge>{logins[contact.login]}</Badge>
                  </p>
                  <p className="text-sm text-muted-foreground">
                    {[contact.email, contact.phone].filter(Boolean).join(", ") || t("No contact")}
                  </p>
                </div>
                {show && (
                  <div className="flex flex-wrap gap-x-4">
                    {contact.login !== "active" && contact.email && invites && (
                      <Button variant="quiet" onClick={() => show({ name: "invite", contact })}>
                        {contact.login === "none" ? t("Invite") : t("Invite again")}
                        <span className="sr-only"> {contact.name}</span>
                      </Button>
                    )}
                    <Button variant="quiet" onClick={() => show({ name: "remove", contact })}>
                      {t("Remove")}
                      <span className="sr-only"> {contact.name}</span>
                    </Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </Panel>
    </Section>
  );
}

function Dialogs({
  vendor,
  open,
  close,
  finish,
}: {
  vendor: Vendor;
  open: Open | undefined;
  close: () => void;
  finish: (message: string) => Promise<unknown>;
}) {
  const params = { path: { vendorId: vendor.id } };
  switch (open?.name) {
    case undefined:
      return null;
    case "edit":
      return (
        <VendorForm
          title={t("Edit vendor")}
          vendor={vendor}
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/vendors/{vendorId}", {
                params,
                body: { ...values, version: vendor.version },
              }),
            );
            await finish(t("The changes were saved."));
          }}
        />
      );
    case "approve":
      return (
        <ActionDialog
          title={t("Approve {name}?", { name: vendor.name })}
          confirm={t("Approve")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/vendors/{vendorId}/approve", { params }));
            await finish(t("The vendor was approved. Orders are possible now."));
          }}
        >
          <p>{t("Check the documents first. Bank details are approved on their own.")}</p>
        </ActionDialog>
      );
    case "decline":
      return (
        <ReasonDialog
          title={t("Do not approve {name}?", { name: vendor.name })}
          confirm={t("Do not approve")}
          onClose={close}
          onSave={async (reason) => {
            await call(api.POST("/vendors/{vendorId}/decline", { params, body: { reason } }));
            await finish(t("The vendor was not approved."));
          }}
        />
      );
    case "block":
      return (
        <ReasonDialog
          title={t("Block {name}?", { name: vendor.name })}
          confirm={t("Block")}
          onClose={close}
          onSave={async (reason) => {
            await call(api.POST("/vendors/{vendorId}/block", { params, body: { reason } }));
            await finish(t("The vendor is blocked."));
          }}
        >
          <p>
            {t(
              "Their logins stop working here, and nothing new can be ordered from them or approved for them.",
            )}
          </p>
        </ReasonDialog>
      );
    case "unblock":
      return (
        <ActionDialog
          title={t("Allow {name} again?", { name: vendor.name })}
          confirm={t("Allow again")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/vendors/{vendorId}/unblock", { params }));
            await finish(t("Orders from this vendor are possible again."));
          }}
        >
          <p>{t("Their logins work again as well.")}</p>
        </ActionDialog>
      );
    case "contact":
      return (
        <FormDialog
          title={t("Add a person")}
          schema={z.object({ name: text(120), email: optionalEmail, phone: optionalText(40) })}
          defaults={{ name: "", email: "", phone: "" }}
          save={t("Add person")}
          onClose={close}
          onSave={async (body) => {
            await call(api.POST("/vendors/{vendorId}/contacts", { params, body }));
            await finish(t("The person was added. Invite them, so that they get a login."));
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} />
              <Input
                form={form}
                name="email"
                type="email"
                label={t("Email (optional)")}
                hint={t("Needed for a login.")}
              />
              <Input form={form} name="phone" type="tel" label={t("Phone (optional)")} />
            </>
          )}
        </FormDialog>
      );
    case "invite":
      return (
        <ActionDialog
          title={t("Invite {name}?", { name: open.contact.name })}
          confirm={t("Send invitation")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/vendor-contacts/{contactId}/invite", {
                params: { path: { contactId: open.contact.id } },
              }),
            );
            await finish(t("{name} gets an email.", { name: open.contact.name }));
          }}
        >
          <p>
            {t(
              "They see only what concerns {name}: requests for prices, orders, contracts, bills, documents and bank details.",
              { name: vendor.name },
            )}
          </p>
        </ActionDialog>
      );
    case "remove":
      return (
        <ActionDialog
          title={t("Remove {name}?", { name: open.contact.name })}
          confirm={t("Remove")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/vendor-contacts/{contactId}", {
                params: { path: { contactId: open.contact.id } },
              }),
            );
            await finish(t("{name} was removed.", { name: open.contact.name }));
          }}
        >
          <p>{t("A login for this vendor stops working at once.")}</p>
        </ActionDialog>
      );
    case "approve-bank":
      return (
        <FormDialog
          title={t("Approve these bank details?")}
          schema={z.object({ account_number: accountNumber })}
          defaults={{ account_number: "" }}
          save={t("Approve")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/vendor-bank-details/{bankDetailsId}/approve", {
                params: { path: { bankDetailsId: open.bank.id } },
                body,
              }),
            );
            await finish(t("From now on, the vendor is paid to this account."));
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "{holder}, {bank_name}, {bank_code}. Call the vendor on a number that you already know, and ask whether they sent this.",
                  {
                    holder: open.bank.holder,
                    bank_name: open.bank.bank_name,
                    bank_code: open.bank.bank_code,
                  },
                )}
              </p>
              <Input
                form={form}
                name="account_number"
                label={t("Account number")}
                hint={t("Type it from the proof. It has to match what was entered.")}
              />
            </>
          )}
        </FormDialog>
      );
    case "decline-bank":
      return (
        <ReasonDialog
          title={t("Do not approve these bank details?")}
          confirm={t("Do not approve")}
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/vendor-bank-details/{bankDetailsId}/decline", {
                params: { path: { bankDetailsId: open.bank.id } },
                body: { reason },
              }),
            );
            await finish(t("They were not approved. Earlier details stay in use."));
          }}
        />
      );
    case "withdraw-bank":
      return (
        <ActionDialog
          title={t("Take back these bank details?")}
          confirm={t("Take back")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/vendor-bank-details/{bankDetailsId}/withdraw", {
                params: { path: { bankDetailsId: open.bank.id } },
              }),
            );
            await finish(t("They were taken back. Earlier details stay in use."));
          }}
        >
          <p>{t("Use this when something was entered wrongly.")}</p>
        </ActionDialog>
      );
  }
}
