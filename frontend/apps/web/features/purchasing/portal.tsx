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
              title="Orders and bills"
              intro="Your login does not belong to a vendor any more. Ask the office of the society."
            />
          );
        }
        return (
          <>
            {rows.length > 1 && (
              <label className="mb-3 flex flex-wrap items-center gap-x-3">
                Work for
                <select
                  className="control w-auto max-w-full font-semibold"
                  value={vendor.id}
                  onChange={(event) => setChosen(event.target.value)}
                >
                  {rows.map((v) => (
                    <option key={v.id} value={v.id}>
                      {v.buyer} as {v.name}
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
      <PageHeader title={vendor.name} intro={`What you supply to ${vendor.buyer}.`} />
      <Done message={done} />
      <Loaded query={query}>
        {(all) => (
          <div className="space-y-8">
            {all.status === "new" && (
              <Notice>
                {all.buyer} has not approved you yet. Add your documents and bank details, so that
                they can.
              </Notice>
            )}
            <Asked all={all} />
            <Ordered all={all} />
            <Section
              title="Your bills"
              action={
                uses &&
                billable(all).length > 0 && (
                  <Button onClick={() => show({ name: "bill" })}>Send a bill</Button>
                )
              }
            >
              <BillTable
                rows={all.bills}
                currency={all.currency}
                empty="You have not sent a bill yet. You can when there is an order or a contract."
                action={(bill) => (
                  <div className="flex flex-wrap gap-x-4">
                    <OpenFile
                      words="Download"
                      about={`bill ${bill.vendor_number}`}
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
              <Section title="Your contracts">
                <ContractTable
                  rows={all.contracts}
                  currency={all.currency}
                  name={(contract) => (
                    <>
                      <span className="font-medium">{contract.title}</span>{" "}
                      <OpenFile
                        words="Download"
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
                  finish("The bill was sent. Now add the bill itself as a file.", {
                    name: "file",
                    bill,
                  })
                }
              />
            )}
            {open?.name === "file" && (
              <FileDialog
                title="Add the bill"
                save="Add file"
                onClose={close}
                onSend={async (form) => {
                  await call(
                    api.POST("/vendor-portal/bills/{billId}/file", {
                      params: { path: { billId: open.bill } },
                      body: { file: "" },
                      bodySerializer: () => form,
                    }),
                  );
                  await finish("The bill was sent with its file.");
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
  if (i.declined) return ["You send no price", false];
  if (i.won) return ["You got the order", false];
  if (i.open) return i.quoted_at ? ["Price sent", false] : ["Waits for your price", true];
  return ["Closed", false];
}

function Asked({ all }: { all: PortalVendorDetails }) {
  return (
    <Section title="Prices they ask for">
      <Panel>
        {all.quotations.length === 0 ? (
          <Empty>Nobody has asked you for a price yet.</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">What</th>
                <th scope="col">Answer by</th>
                <th scope="col" className="amount">
                  Your price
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
                  <td data-label="Answer by">{formatDateTime(invitation.closes_at)}</td>
                  <td data-label="Your price" className="amount">
                    {invitation.total_minor === null
                      ? "None"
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
    <Section title="Orders for you">
      <Panel>
        {all.orders.length === 0 ? (
          <Empty>There is no order for you yet.</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">Order</th>
                <th scope="col">Deliver by</th>
                <th scope="col" className="amount">
                  Amount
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
                  <td data-label="Deliver by">{formatDay(order.deliver_by)}</td>
                  <td data-label="Amount" className="amount">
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
      `order ${order.id}`,
      `Order ${order.number}: ${order.title}`,
    ]),
  ...all.contracts
    .filter((contract) => contract.status === "approved" || contract.status === "ended")
    .map((contract): [string, string] => [
      `contract ${contract.id}`,
      `Contract ${contract.number}: ${contract.title}`,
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
      title="Send a bill"
      schema={z.object({
        for: chosen("Choose what the bill is for."),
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
      save="Next, add the file"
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
            label="For which order or contract?"
            empty="Choose one"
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
            <Back href="/vendor">Everything for {invitation.buyer}</Back>
            <PageHeader
              title={invitation.title}
              intro={`${invitation.buyer} asks you for a price.`}
              action={
                answers && (
                  <div className="flex flex-wrap gap-3">
                    {!sent && !invitation.declined && (
                      <Button onClick={() => show({ name: "decline" })}>Send no price</Button>
                    )}
                    {sent && (
                      <Button onClick={() => show({ name: "file" })}>
                        {sent.has_file ? "Replace the file" : "Add a file"}
                      </Button>
                    )}
                    <Button variant="primary" onClick={() => show({ name: "quote" })}>
                      {sent ? "Change your price" : "Send your price"}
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
                    state={["Price sent", false]}
                  >
                    {sent.has_file && <span className="text-muted-foreground">With your file</span>}
                  </Headline>
                )}
                {invitation.declined && (
                  <p>
                    <Badge>You send no price</Badge>
                  </p>
                )}
                <Facts items={invitationFacts(invitation)} />
                {invitation.note && <Prose>{invitation.note}</Prose>}
                <p className="text-sm text-muted-foreground">
                  {invitation.open
                    ? "You can change your price until then. Nobody sees it before, and other vendors never do."
                    : "The time is over. You get a message if you get the order."}
                </p>
              </Panel>
              <Section title="What they need">
                <Panel>
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">What</th>
                        <th scope="col">How many</th>
                        {sent && (
                          <th scope="col" className="amount">
                            Your price for one
                          </th>
                        )}
                      </tr>
                    </thead>
                    <tbody>
                      {invitation.items.map((item) => (
                        <tr key={item.id}>
                          <td>{item.description}</td>
                          <td data-label="How many">
                            {item.quantity} {item.unit}
                          </td>
                          {sent && (
                            <td data-label="Your price for one" className="amount">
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
                title="Send no price?"
                confirm="Send no price"
                onClose={close}
                onSave={async () => {
                  await call(
                    api.POST("/vendor-portal/quotation-requests/{invitationId}/decline", {
                      params,
                    }),
                  );
                  await finish("Thank you. They know that you send no price.");
                }}
              >
                <p>You can still send one later, as long as the time is not over.</p>
              </ActionDialog>
            )}
            {open?.name === "file" && sent && (
              <FileDialog
                title="Add your quotation"
                save="Add file"
                onClose={close}
                onSend={async (form) => {
                  await call(
                    api.POST("/vendor-portal/quotations/{quotationId}/file", {
                      params: { path: { quotationId: sent.id } },
                      body: { file: "" }, // The form is what is sent.
                      bodySerializer: () => form,
                    }),
                  );
                  await finish("The file was added.");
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
  const facts: [string, ReactNode][] = [["Answer by", formatDateTime(invitation.closes_at)]];
  if (invitation.needed_by) facts.push(["Needed by", formatDay(invitation.needed_by)]);
  const sent = invitation.quotation;
  if (sent) {
    if (sent.delivery_days !== null) facts.push(["You deliver in", `${sent.delivery_days} days`]);
    if (sent.valid_until) facts.push(["Your price holds until", formatDay(sent.valid_until)]);
    if (sent.terms) facts.push(["Your conditions", sent.terms]);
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
      title={sent ? "Change your price" : "Send your price"}
      schema={z.object(quotationForm(invitation.currency))}
      defaults={{
        ...typedPrices(invitation),
        delivery_days: sent?.delivery_days?.toString() ?? "",
        valid_until: sent?.valid_until ?? "",
        terms: sent?.terms ?? "",
      }}
      save="Send price"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/vendor-portal/quotation-requests/{invitationId}/quotation", {
            params: { path: { invitationId: invitation.id } },
            body,
          }),
        );
        await onDone("Your price was sent.");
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
              label="Days to deliver (optional)"
            />
            <Input
              form={form}
              name="valid_until"
              type="date"
              min={today()}
              label="Price holds until (optional)"
            />
          </div>
          <TextArea form={form} name="terms" label="Conditions (optional)" rows={2} />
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
            <Back href="/vendor">Everything for {order.buyer}</Back>
            <PageHeader
              title={order.title}
              intro={`Order ${order.number} from ${order.buyer}.`}
              action={
                agrees && (
                  <Button variant="primary" onClick={() => show({ name: "confirm" })}>
                    Agree to this order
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
                    ["Deliver by", formatDay(order.deliver_by)],
                    ["Ordered", order.approved_at ? formatDateTime(order.approved_at) : "Not yet"],
                    [
                      "You agreed",
                      order.confirmed_at ? formatDateTime(order.confirmed_at) : "Not yet",
                    ],
                  ]}
                />
                {order.terms && <Prose>{order.terms}</Prose>}
              </Panel>
              <Section title="Things to deliver">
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
                title="Agree to this order?"
                confirm="Agree"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/vendor-portal/orders/{orderId}/confirm", { params }));
                  await finish("Thank you. They know that you will deliver.");
                }}
              >
                <p>
                  You deliver by {formatDay(order.deliver_by)} for{" "}
                  {formatMoney(order.total_minor, order.currency)}. To agree on something else, call{" "}
                  {order.buyer} first.
                </p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
