"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState, type ReactNode } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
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
  type PortalInvitationDetails,
  type PortalVendor,
  type PortalVendorDetails,
} from "@/lib/api/client";
import { chosen } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { BillFields, billForm, BillTable } from "./bills";
import { ContractTable } from "./contracts";
import { Back, Headline, StateBadge } from "./frame";
import { OrderItems } from "./orders";
import { BankAccounts, Documents } from "./papers";
import { noPrices, Prices, type PriceFields } from "./prices";
import { quotationForm } from "./quotations";
import { orderStates, type State } from "./words";

/** What a vendor sees of the society: only what concerns them. */
export function VendorHome() {
  const vendors = useQuery({
    queryKey: ["vendor-portal"],
    queryFn: async () => (await call(api.GET("/vendor-portal"))).data,
  });
  const [chosenId, setChosen] = useState<string>();
  return (
    <Loaded query={vendors}>
      {(rows) => {
        const vendor = rows.find((v) => v.id === chosenId) ?? rows[0];
        if (!vendor) {
          return (
            <PageHeader
              title={t("Orders and bills")}
              intro={t(
                "Your login does not belong to a vendor any more. Ask the office of the society.",
              )}
            />
          );
        }
        return (
          <>
            {rows.length > 1 && (
              <label className="mb-3 flex flex-wrap items-center gap-x-3">
                {t("Work for")}
                <select
                  className="control w-auto max-w-full font-semibold"
                  value={vendor.id}
                  onChange={(event) => setChosen(event.target.value)}
                >
                  {rows.map((v) => (
                    <option key={v.id} value={v.id}>
                      {t("{buyer} as {name}", { buyer: v.buyer, name: v.name })}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <OneVendor key={vendor.id} vendor={vendor} />
          </>
        );
      }}
    </Loaded>
  );
}

function OneVendor({ vendor }: { vendor: PortalVendor }) {
  const params = { path: { vendorId: vendor.id } };
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "bill" } | { name: "file"; bill: string }
  >();
  const query = useQuery({
    queryKey: ["vendor-portal", vendor.id],
    queryFn: async () =>
      (await call(api.GET("/vendor-portal/vendors/{vendorId}", { params }))).data,
  });
  const uses = may("procurement.portal.use");
  return (
    <>
      <PageHeader
        title={vendor.name}
        intro={t("What you supply to {buyer}.", { buyer: vendor.buyer })}
      />
      <Done message={done} />
      <Loaded query={query}>
        {(all) => (
          <div className="space-y-8">
            {all.status === "new" && (
              <Notice>
                {t(
                  "{buyer} has not approved you yet. Add your documents and bank details, so that they can.",
                  { buyer: all.buyer },
                )}
              </Notice>
            )}
            <Asked all={all} />
            <Ordered all={all} />
            <Section
              title={t("Your bills")}
              action={
                uses &&
                billable(all).length > 0 && (
                  <Button onClick={() => show({ name: "bill" })}>{t("Send a bill")}</Button>
                )
              }
            >
              <BillTable
                rows={all.bills}
                currency={all.currency}
                empty={t(
                  "You have not sent a bill yet. You can when there is an order or a contract.",
                )}
                action={(bill) => (
                  <div className="flex flex-wrap gap-x-4">
                    <OpenFile
                      words={t("Download")}
                      about={t("bill {vendor_number}", { vendor_number: bill.vendor_number })}
                      read={() =>
                        call(
                          api.GET("/vendor-portal/bills/{billId}/file", {
                            params: { path: { billId: bill.id } },
                          }),
                        )
                      }
                    />
                  </div>
                )}
              />
            </Section>
            {all.contracts.length > 0 && (
              <Section title={t("Your contracts")}>
                <ContractTable
                  rows={all.contracts}
                  currency={all.currency}
                  name={(contract) => (
                    <>
                      <span className="font-medium">{contract.title}</span>{" "}
                      <OpenFile
                        words={t("Download")}
                        about={contract.title}
                        read={() =>
                          call(
                            api.GET("/vendor-portal/contracts/{contractId}/file", {
                              params: { path: { contractId: contract.id } },
                            }),
                          )
                        }
                      />
                    </>
                  )}
                />
              </Section>
            )}
            <BankAccounts
              details={all.bank_details}
              add={
                uses
                  ? (body) =>
                      call(
                        api.POST("/vendor-portal/vendors/{vendorId}/bank-details", {
                          params,
                          body,
                        }),
                      )
                  : undefined
              }
              sendProof={(bankDetailsId, form) =>
                call(
                  api.POST("/vendor-portal/bank-details/{bankDetailsId}/proof", {
                    params: { path: { bankDetailsId } },
                    body: { file: "" }, // The form is what is sent.
                    bodySerializer: () => form,
                  }),
                )
              }
              onDone={finish}
            />
            <Documents
              documents={all.documents}
              add={
                uses
                  ? (body) =>
                      call(
                        api.POST("/vendor-portal/vendors/{vendorId}/documents", { params, body }),
                      )
                  : undefined
              }
              send={(documentId, form) =>
                call(
                  api.POST("/vendor-portal/documents/{documentId}/file", {
                    params: { path: { documentId } },
                    body: { file: "" },
                    bodySerializer: () => form,
                  }),
                )
              }
              read={(documentId) =>
                call(
                  api.GET("/vendor-portal/documents/{documentId}/file", {
                    params: { path: { documentId } },
                  }),
                )
              }
              onDone={finish}
            />
            {open?.name === "bill" && (
              <SendBill
                all={all}
                onClose={close}
                onDone={(bill) =>
                  finish(t("The bill was sent. Now add the bill itself as a file."), {
                    name: "file",
                    bill,
                  })
                }
              />
            )}
            {open?.name === "file" && (
              <FileDialog
                title={t("Add the bill")}
                save={t("Add file")}
                onClose={close}
                onSend={async (form) => {
                  await call(
                    api.POST("/vendor-portal/bills/{billId}/file", {
                      params: { path: { billId: open.bill } },
                      body: { file: "" },
                      bodySerializer: () => form,
                    }),
                  );
                  await finish(t("The bill was sent with its file."));
                }}
              />
            )}
          </div>
        )}
      </Loaded>
    </>
  );
}

function invitationState(i: PortalVendorDetails["quotations"][number]): State {
  if (i.declined) return [t("You send no price"), false];
  if (i.won) return [t("You got the order"), false];
  if (i.open) return i.quoted_at ? [t("Price sent"), false] : [t("Waits for your price"), true];
  return [t("Closed"), false];
}

function Asked({ all }: { all: PortalVendorDetails }) {
  return (
    <Section title={t("Prices they ask for")}>
      <Panel>
        {all.quotations.length === 0 ? (
          <Empty>{t("Nobody has asked you for a price yet.")}</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">{t("What")}</th>
                <th scope="col">{t("Answer by")}</th>
                <th scope="col" className="amount">
                  {t("Your price")}
                </th>
              </tr>
            </thead>
            <tbody>
              {all.quotations.map((invitation) => (
                <tr key={invitation.id}>
                  <td>
                    <Link href={`/vendor/quotations/${invitation.id}`} className="link">
                      {invitation.title}
                    </Link>{" "}
                    <StateBadge state={invitationState(invitation)} />
                  </td>
                  <td data-label={t("Answer by")}>{formatDateTime(invitation.closes_at)}</td>
                  <td data-label={t("Your price")} className="amount">
                    {invitation.total_minor === null
                      ? t("None")
                      : formatMoney(invitation.total_minor, all.currency)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
    </Section>
  );
}

function Ordered({ all }: { all: PortalVendorDetails }) {
  return (
    <Section title={t("Orders for you")}>
      <Panel>
        {all.orders.length === 0 ? (
          <Empty>{t("There is no order for you yet.")}</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">{t("Order")}</th>
                <th scope="col">{t("Deliver by")}</th>
                <th scope="col" className="amount">
                  {t("Amount")}
                </th>
              </tr>
            </thead>
            <tbody>
              {all.orders.map((order) => (
                <tr key={order.id}>
                  <td>
                    <Link href={`/vendor/orders/${order.id}`} className="link">
                      {order.number}. {order.title}
                    </Link>{" "}
                    <StateBadge state={orderStates[order.status]} />
                  </td>
                  <td data-label={t("Deliver by")}>{formatDay(order.deliver_by)}</td>
                  <td data-label={t("Amount")} className="amount">
                    {formatMoney(order.total_minor, all.currency)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
    </Section>
  );
}

/** What a bill can be for. */
const billable = (all: PortalVendorDetails): [string, string][] => [
  ...all.orders
    .filter((order) => order.status === "approved" || order.status === "received")
    .map((order): [string, string] => [
      t("order {id}", { id: order.id }),
      t("Order {number}: {title}", { number: order.number, title: order.title }),
    ]),
  ...all.contracts
    .filter((contract) => contract.status === "approved" || contract.status === "ended")
    .map((contract): [string, string] => [
      t("contract {id}", { id: contract.id }),
      t("Contract {number}: {title}", { number: contract.number, title: contract.title }),
    ]),
];

function SendBill({
  all,
  onClose,
  onDone,
}: {
  all: PortalVendorDetails;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const options = billable(all);
  return (
    <FormDialog
      title={t("Send a bill")}
      schema={z.object({
        for: chosen(t("Choose what the bill is for.")),
        ...billForm(all.currency),
      })}
      defaults={{
        for: options.length === 1 ? options[0]![0] : "",
        vendor_number: "",
        description: "",
        billed_on: today(),
        due_on: "",
        total_minor: "",
      }}
      save={t("Next, add the file")}
      onClose={onClose}
      onSave={async ({ for: source, ...body }, key) => {
        const [kind, id = null] = source.split(" ");
        const { data } = await call(
          api.POST("/vendor-portal/vendors/{vendorId}/bills", {
            params: { path: { vendorId: all.id }, header: { "Idempotency-Key": key } },
            body: {
              ...body,
              vendor_id: all.id,
              order_id: kind === "order" ? id : null,
              contract_id: kind === "contract" ? id : null,
              account_id: null,
              resolution_id: null,
            },
          }),
        );
        await onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="for"
            label={t("For which order or contract?")}
            empty={t("Choose one")}
            options={options}
          />
          <BillFields form={form} currency={all.currency} />
        </>
      )}
    </FormDialog>
  );
}

const typedPrices = (invitation: PortalInvitationDetails): PriceFields => {
  const sent = invitation.quotation;
  if (!sent) return noPrices(invitation.items);
  return {
    items: invitation.items.map((item) => ({
      requisition_item_id: item.id,
      unit_price_minor: typedMoney(
        sent.items.find((price) => price.requisition_item_id === item.id)?.unit_price_minor ?? 0,
        invitation.currency,
      ),
    })),
    other_minor: sent.other_minor ? typedMoney(sent.other_minor, invitation.currency) : "",
  };
};

export function VendorQuotation({ id }: { id: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "quote" | "decline" | "file";
  }>();
  const params = { path: { invitationId: id } };
  const query = useQuery({
    queryKey: ["vendor-invitation", id],
    queryFn: async () =>
      (await call(api.GET("/vendor-portal/quotation-requests/{invitationId}", { params }))).data,
  });
  return (
    <Loaded query={query}>
      {(invitation) => {
        const sent = invitation.quotation;
        const answers = invitation.open && may("procurement.portal.use");
        return (
          <>
            <Back href="/vendor">{t("Everything for {buyer}", { buyer: invitation.buyer })}</Back>
            <PageHeader
              title={invitation.title}
              intro={t("{buyer} asks you for a price.", { buyer: invitation.buyer })}
              action={
                answers && (
                  <div className="flex flex-wrap gap-3">
                    {!sent && !invitation.declined && (
                      <Button onClick={() => show({ name: "decline" })}>
                        {t("Send no price")}
                      </Button>
                    )}
                    {sent && (
                      <Button onClick={() => show({ name: "file" })}>
                        {sent.has_file ? t("Replace the file") : t("Add a file")}
                      </Button>
                    )}
                    <Button variant="primary" onClick={() => show({ name: "quote" })}>
                      {sent ? t("Change your price") : t("Send your price")}
                    </Button>
                  </div>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-8">
              <Panel className="space-y-5 p-6">
                {sent && (
                  <Headline
                    minor={sent.total_minor}
                    currency={invitation.currency}
                    state={[t("Price sent"), false]}
                  >
                    {sent.has_file && (
                      <span className="text-muted-foreground">{t("With your file")}</span>
                    )}
                  </Headline>
                )}
                {invitation.declined && (
                  <p>
                    <Badge>{t("You send no price")}</Badge>
                  </p>
                )}
                <Facts items={invitationFacts(invitation)} />
                {invitation.note && <Prose>{invitation.note}</Prose>}
                <p className="text-sm text-muted-foreground">
                  {invitation.open
                    ? t(
                        "You can change your price until then. Nobody sees it before, and other vendors never do.",
                      )
                    : t("The time is over. You get a message if you get the order.")}
                </p>
              </Panel>
              <Section title={t("What they need")}>
                <Panel>
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("What")}</th>
                        <th scope="col">{t("How many")}</th>
                        {sent && (
                          <th scope="col" className="amount">
                            {t("Your price for one")}
                          </th>
                        )}
                      </tr>
                    </thead>
                    <tbody>
                      {invitation.items.map((item) => (
                        <tr key={item.id}>
                          <td>{item.description}</td>
                          <td data-label={t("How many")}>
                            {item.quantity} {item.unit}
                          </td>
                          {sent && (
                            <td data-label={t("Your price for one")} className="amount">
                              {formatMoney(
                                sent.items.find((p) => p.requisition_item_id === item.id)
                                  ?.unit_price_minor ?? 0,
                                invitation.currency,
                              )}
                            </td>
                          )}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </Panel>
              </Section>
            </div>
            {open?.name === "quote" && (
              <SendPrice invitation={invitation} onClose={close} onDone={finish} />
            )}
            {open?.name === "decline" && (
              <ActionDialog
                title={t("Send no price?")}
                confirm={t("Send no price")}
                onClose={close}
                onSave={async () => {
                  await call(
                    api.POST("/vendor-portal/quotation-requests/{invitationId}/decline", {
                      params,
                    }),
                  );
                  await finish(t("Thank you. They know that you send no price."));
                }}
              >
                <p>{t("You can still send one later, as long as the time is not over.")}</p>
              </ActionDialog>
            )}
            {open?.name === "file" && sent && (
              <FileDialog
                title={t("Add your quotation")}
                save={t("Add file")}
                onClose={close}
                onSend={async (form) => {
                  await call(
                    api.POST("/vendor-portal/quotations/{quotationId}/file", {
                      params: { path: { quotationId: sent.id } },
                      body: { file: "" }, // The form is what is sent.
                      bodySerializer: () => form,
                    }),
                  );
                  await finish(t("The file was added."));
                }}
              />
            )}
          </>
        );
      }}
    </Loaded>
  );
}

function invitationFacts(invitation: PortalInvitationDetails): [string, ReactNode][] {
  const facts: [string, ReactNode][] = [[t("Answer by"), formatDateTime(invitation.closes_at)]];
  if (invitation.needed_by) facts.push([t("Needed by"), formatDay(invitation.needed_by)]);
  const sent = invitation.quotation;
  if (sent) {
    if (sent.delivery_days !== null)
      facts.push([
        t("You deliver in"),
        t("{delivery_days} days", { delivery_days: sent.delivery_days }),
      ]);
    if (sent.valid_until) facts.push([t("Your price holds until"), formatDay(sent.valid_until)]);
    if (sent.terms) facts.push([t("Your conditions"), sent.terms]);
  }
  return facts;
}

function SendPrice({
  invitation,
  onClose,
  onDone,
}: {
  invitation: PortalInvitationDetails;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const sent = invitation.quotation;
  return (
    <FormDialog
      title={sent ? t("Change your price") : t("Send your price")}
      schema={z.object(quotationForm(invitation.currency))}
      defaults={{
        ...typedPrices(invitation),
        delivery_days: sent?.delivery_days?.toString() ?? "",
        valid_until: sent?.valid_until ?? "",
        terms: sent?.terms ?? "",
      }}
      save={t("Send price")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/vendor-portal/quotation-requests/{invitationId}/quotation", {
            params: { path: { invitationId: invitation.id } },
            body,
          }),
        );
        await onDone(t("Your price was sent."));
      }}
    >
      {(form) => (
        <>
          <Prices form={form} items={invitation.items} currency={invitation.currency} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="delivery_days"
              inputMode="numeric"
              label={t("Days to deliver (optional)")}
            />
            <Input
              form={form}
              name="valid_until"
              type="date"
              min={today()}
              label={t("Price holds until (optional)")}
            />
          </div>
          <TextArea form={form} name="terms" label={t("Conditions (optional)")} rows={2} />
        </>
      )}
    </FormDialog>
  );
}

export function VendorOrder({ id }: { id: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "confirm" }>();
  const params = { path: { orderId: id } };
  const query = useQuery({
    queryKey: ["vendor-order", id],
    queryFn: async () => (await call(api.GET("/vendor-portal/orders/{orderId}", { params }))).data,
  });
  return (
    <Loaded query={query}>
      {(order) => {
        const agrees =
          order.status === "approved" && !order.confirmed_at && may("procurement.portal.use");
        return (
          <>
            <Back href="/vendor">{t("Everything for {buyer}", { buyer: order.buyer })}</Back>
            <PageHeader
              title={order.title}
              intro={t("Order {number} from {buyer}.", {
                number: order.number,
                buyer: order.buyer,
              })}
              action={
                agrees && (
                  <Button variant="primary" onClick={() => show({ name: "confirm" })}>
                    {t("Agree to this order")}
                  </Button>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-8">
              <Panel className="space-y-5 p-6">
                <Headline
                  minor={order.total_minor}
                  currency={order.currency}
                  state={orderStates[order.status]}
                />
                <Facts
                  items={[
                    [t("Deliver by"), formatDay(order.deliver_by)],
                    [
                      t("Ordered"),
                      order.approved_at ? formatDateTime(order.approved_at) : t("Not yet"),
                    ],
                    [
                      t("You agreed"),
                      order.confirmed_at ? formatDateTime(order.confirmed_at) : t("Not yet"),
                    ],
                  ]}
                />
                {order.terms && <Prose>{order.terms}</Prose>}
              </Panel>
              <Section title={t("Things to deliver")}>
                <OrderItems
                  items={order.items}
                  other={order.other_minor}
                  total={order.total_minor}
                  currency={order.currency}
                  received
                />
              </Section>
            </div>
            {open && (
              <ActionDialog
                title={t("Agree to this order?")}
                confirm={t("Agree")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/vendor-portal/orders/{orderId}/confirm", { params }));
                  await finish(t("Thank you. They know that you will deliver."));
                }}
              >
                <p>
                  {t(
                    "You deliver by {deliver_by} for {total_minor}. To agree on something else, call {buyer} first.",
                    {
                      deliver_by: formatDay(order.deliver_by),
                      total_minor: formatMoney(order.total_minor, order.currency),
                      buyer: order.buyer,
                    },
                  )}
                </p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
