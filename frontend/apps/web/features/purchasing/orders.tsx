"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
} from "@/components/forms";
import {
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
  type PurchaseOrder,
  type PurchaseOrderItem,
  type PurchasingPlace,
} from "@/lib/api/client";
import { day, optionalText } from "@/lib/forms";
import { formatDate, formatDay, formatMoney, today } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { BillTable, NewBill } from "./bills";
import { usePlaces, useVendorBills } from "./data";
import {
  ApprovalSteps,
  Back,
  BudgetNote,
  Explained,
  Headline,
  InPlace,
  OpenOnly,
  PurchasingTabs,
  StateBadge,
} from "./frame";
import { orderStates, quantity } from "./words";

export function Orders() {
  return (
    <InPlace title="Orders">
      {(place) => (
        <>
          <PageHeader
            title="Orders"
            intro="What was ordered, from whom and for how much. An order is made from a request."
          />
          <OrderList place={place} />
        </>
      )}
    </InPlace>
  );
}

function OrderList({ place }: { place: PurchasingPlace }) {
  const [all, setAll] = useState(false);
  const orders = useQuery({
    queryKey: ["purchase-orders", place.book_id, all],
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/purchase-orders", {
            params: { path: { bookId: place.book_id }, query: { open: !all || undefined } },
          }),
        )
      ).data,
  });
  return (
    <>
      <OpenOnly all={all} onChange={setAll} words="Show finished orders as well" />
      <Loaded query={orders}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{all ? "Nothing was ordered yet." : "No order is open."}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Order</th>
                    <th scope="col">Vendor</th>
                    <th scope="col">Deliver by</th>
                    <th scope="col" className="amount">
                      Amount
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((order) => (
                    <tr key={order.id}>
                      <td>
                        <Link href={`/purchasing/orders/${order.id}`} className="link">
                          {order.number}. {order.title}
                        </Link>{" "}
                        <StateBadge
                          state={
                            order.status === "approved" && order.deliver_by < today()
                              ? ["Late", true]
                              : orderStates[order.status]
                          }
                        />
                      </td>
                      <td data-label="Vendor">{order.vendor_name}</td>
                      <td data-label="Deliver by">{formatDay(order.deliver_by)}</td>
                      <td data-label="Amount" className="amount">
                        {formatMoney(order.total_minor, place.currency)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
    </>
  );
}

type Open = {
  name: "approve" | "decline" | "withdraw" | "cancel" | "receive" | "rate" | "bill";
};

export function OrderDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const openNew = useOpenNew();
  const params = { path: { orderId: id } };
  const query = useQuery({
    queryKey: ["purchase-order", id],
    queryFn: async () => (await call(api.GET("/purchase-orders/{orderId}", { params }))).data,
  });
  const { may } = usePlaces(query.data?.book_id);
  return (
    <>
      <PurchasingTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(order) => {
          const waiting = order.status === "waiting";
          const placed = order.status === "approved";
          const manages = may("purchase_order.manage");
          const billable = (placed || order.status === "received") && may("bill.record");
          const facts: [string, React.ReactNode][] = [
            [
              "Vendor",
              <Link key="vendor" href={`/purchasing/vendors/${order.vendor_id}`} className="link">
                {order.vendor_name}
              </Link>,
            ],
            ["Deliver by", formatDay(order.deliver_by)],
            ["Budget", order.account_name],
            ...(order.resolution ? [["Resolution", order.resolution] as [string, string]] : []),
            ...(placed || order.received_at
              ? [
                  [
                    "Vendor agreed",
                    order.confirmed_at ? formatDate(order.confirmed_at) : "Not yet",
                  ] as [string, string],
                ]
              : []),
          ];
          return (
            <>
              <Back href="/purchasing/orders">All orders</Back>
              <PageHeader
                title={order.title}
                intro={
                  <>
                    Order {order.number}, made by {order.created_by ?? "someone"} for{" "}
                    <Link href={`/purchasing/requests/${order.requisition_id}`} className="link">
                      request {order.requisition_number}
                    </Link>
                    .
                  </>
                }
                action={
                  <div className="flex flex-wrap gap-3">
                    {waiting && manages && (
                      <Button onClick={() => show({ name: "withdraw" })}>Take back</Button>
                    )}
                    {order.approval.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>Do not approve</Button>
                        <Button variant="primary" onClick={() => show({ name: "approve" })}>
                          Approve
                        </Button>
                      </>
                    )}
                    {placed && manages && (
                      <Button onClick={() => show({ name: "cancel" })}>
                        {order.receipts.length > 0 ? "Nothing more is coming" : "Cancel the order"}
                      </Button>
                    )}
                    {billable && (
                      <Button onClick={() => show({ name: "bill" })}>Enter a bill</Button>
                    )}
                    {placed && may("receipt.record") && (
                      <Button variant="primary" onClick={() => show({ name: "receive" })}>
                        Something arrived
                      </Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {order.status === "received" && !order.rating && may("receipt.record") && (
                  <Notice>
                    <p>Everything is here. How well did {order.vendor_name} do?</p>
                    <Button variant="quiet" onClick={() => show({ name: "rate" })}>
                      Rate this order
                    </Button>
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <Headline
                    minor={order.total_minor}
                    currency={order.currency}
                    state={orderStates[order.status]}
                  />
                  {order.reason && <Prose>{order.reason}</Prose>}
                  <Facts items={facts} />
                  {order.terms && <Prose>{order.terms}</Prose>}
                  {order.choice_reason && (
                    <Explained title="Why not the lowest price">{order.choice_reason}</Explained>
                  )}
                  {order.few_quotations_reason && (
                    <Explained title="Why so few prices">{order.few_quotations_reason}</Explained>
                  )}
                  {waiting && (
                    <BudgetNote
                      budget={order.budget}
                      account={order.account_name}
                      currency={order.currency}
                    />
                  )}
                </Panel>
                <Items order={order} />
                {order.receipts.length > 0 && <Receipts order={order} />}
                {(placed || order.status === "received") && may("vendor.view") && (
                  <OrderBills order={order} />
                )}
                <ApprovalSteps approval={order.approval} bookId={order.book_id} waiting={waiting} />
                {order.rating !== null && (
                  <Panel className="p-6">
                    <h2 className="mb-2">Rating</h2>
                    <p>{order.rating} of 5</p>
                    {order.rating_note && <Prose>{order.rating_note}</Prose>}
                  </Panel>
                )}
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title="Approve this order?"
                  confirm="Approve"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/purchase-orders/{orderId}/approve", { params }));
                    await finish("You approved the order.");
                  }}
                >
                  <p>
                    {formatMoney(order.total_minor, order.currency)} to {order.vendor_name}. After
                    the last approval, the vendor gets the order.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title="Do not approve this order?"
                  confirm="Do not approve"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/purchase-orders/{orderId}/decline", { params, body: { reason } }),
                    );
                    await finish("The order was not approved. Purchasing can make another one.");
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title="Take back this order?"
                  confirm="Take back"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/purchase-orders/{orderId}/withdraw", { params }));
                    await finish("The order was taken back.");
                  }}
                >
                  <p>The vendor never sees it. You can make another order from the request.</p>
                </ActionDialog>
              )}
              {open?.name === "cancel" && (
                <ReasonDialog
                  title={
                    order.receipts.length > 0
                      ? "Close this order without the rest?"
                      : "Cancel this order?"
                  }
                  confirm={order.receipts.length > 0 ? "Close the order" : "Cancel the order"}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/purchase-orders/{orderId}/cancel", { params, body: { reason } }),
                    );
                    await finish("Done. The vendor was told.");
                  }}
                >
                  <p>{order.vendor_name} gets a message.</p>
                </ReasonDialog>
              )}
              {open?.name === "receive" && (
                <Receive order={order} onClose={close} onDone={finish} />
              )}
              {open?.name === "rate" && <Rate order={order} onClose={close} onDone={finish} />}
              {open?.name === "bill" && (
                <NewBill
                  bookId={order.book_id}
                  currency={order.currency}
                  source={{ kind: "order", record: order }}
                  onClose={close}
                  onDone={(bill) => openNew(`/purchasing/bills/${bill}`)}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

/** What was ordered with its prices, for both sides. */
export function OrderItems({
  items,
  other,
  total,
  currency,
  received,
}: {
  items: PurchaseOrderItem[];
  other: number;
  total: number;
  currency: string;
  received: boolean;
}) {
  const money = (minor: number) => formatMoney(minor, currency);
  return (
    <Panel>
      <table className="table">
        <thead>
          <tr>
            <th scope="col">What</th>
            <th scope="col">How many</th>
            {received && <th scope="col">Arrived</th>}
            <th scope="col" className="amount">
              Price for one
            </th>
            <th scope="col" className="amount">
              Amount
            </th>
          </tr>
        </thead>
        <tbody>
          {items.map((item) => (
            <tr key={item.id}>
              <td>{item.description}</td>
              <td data-label="How many">{quantity(item.quantity, item.unit)}</td>
              {received && <td data-label="Arrived">{quantity(item.received, item.unit)}</td>}
              <td data-label="Price for one" className="amount">
                {money(item.unit_price_minor)}
              </td>
              <td data-label="Amount" className="amount">
                {money(item.amount_minor)}
              </td>
            </tr>
          ))}
          {other > 0 && (
            <tr>
              <td colSpan={received ? 4 : 3}>Everything else</td>
              <td data-label="Amount" className="amount">
                {money(other)}
              </td>
            </tr>
          )}
        </tbody>
        <tfoot>
          <tr>
            <td colSpan={received ? 4 : 3}>In all</td>
            <td className="amount">{money(total)}</td>
          </tr>
        </tfoot>
      </table>
    </Panel>
  );
}

function Items({ order }: { order: PurchaseOrder }) {
  return (
    <Section title="Things ordered">
      <OrderItems
        items={order.items}
        other={order.other_minor}
        total={order.total_minor}
        currency={order.currency}
        received={order.status === "approved" || order.status === "received"}
      />
    </Section>
  );
}

function Receipts({ order }: { order: PurchaseOrder }) {
  const item = (id: string) => order.items.find((i) => i.id === id);
  return (
    <Section title="Deliveries">
      <Panel>
        <ul className="divide-y divide-border">
          {order.receipts.map((receipt) => (
            <li key={receipt.id} className="space-y-1 px-4 py-3">
              <p>
                <strong>{formatDay(receipt.received_on)}</strong>, taken in by{" "}
                {receipt.received_by ?? "someone"}
              </p>
              <ul className="list-disc pl-5">
                {receipt.items.map((line) => (
                  <li key={line.order_item_id}>
                    {item(line.order_item_id)?.description}:{" "}
                    {quantity(line.quantity, item(line.order_item_id)?.unit ?? "")}
                  </li>
                ))}
              </ul>
              {receipt.note && <Prose>{receipt.note}</Prose>}
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

function OrderBills({ order }: { order: PurchaseOrder }) {
  const bills = useVendorBills(order.book_id, { order_id: order.id });
  return (
    <Section title="Bills">
      <Loaded query={bills}>
        {(rows) => (
          <BillTable rows={rows} currency={order.currency} empty="No bill for this order yet." />
        )}
      </Loaded>
    </Section>
  );
}

const arrived = z
  .string()
  .trim()
  .regex(/^(\d{1,7}(\.\d{1,3})?)?$/, "Enter a number, such as 2 or 2.5.")
  .transform(Number);

function Receive({
  order,
  onClose,
  onDone,
}: {
  order: PurchaseOrder;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const open = order.items.filter((item) => item.received < item.quantity);
  // Thousandths are the smallest part, so this does not show 0.30000000000000004.
  const left = (item: PurchaseOrderItem) =>
    Math.round((item.quantity - item.received) * 1000) / 1000;
  return (
    <FormDialog
      title="What arrived?"
      schema={z.object({
        received_on: day,
        note: optionalText(1000),
        items: z.array(z.object({ order_item_id: z.string(), quantity: arrived })),
      })}
      defaults={{
        received_on: today(),
        note: "",
        items: open.map((item) => ({ order_item_id: item.id, quantity: String(left(item)) })),
      }}
      save="Save delivery"
      onClose={onClose}
      onSave={async ({ items, ...rest }, key) => {
        await call(
          api.POST("/purchase-orders/{orderId}/receipts", {
            params: { path: { orderId: order.id }, header: { "Idempotency-Key": key } },
            body: { ...rest, items: items.filter((item) => item.quantity > 0) },
          }),
        );
        await onDone("The delivery was saved.");
      }}
    >
      {(form) => (
        <>
          <p>Count what is here, and enter only what is in order. Enter 0 for what is missing.</p>
          {open.map((item, i) => (
            <Input
              key={item.id}
              form={form}
              name={`items.${i}.quantity`}
              inputMode="decimal"
              label={item.description}
              hint={`${quantity(left(item), item.unit)} still to come.${item.part_id ? " Goes into the store." : ""}`}
            />
          ))}
          <Input form={form} name="received_on" type="date" max={today()} label="Arrived on" />
          <TextArea form={form} name="note" label="Note (optional)" rows={2} />
        </>
      )}
    </FormDialog>
  );
}

function Rate({
  order,
  onClose,
  onDone,
}: {
  order: PurchaseOrder;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  return (
    <FormDialog
      title={`How well did ${order.vendor_name} do?`}
      schema={z.object({
        rating: z.string().min(1, "Choose one.").transform(Number),
        note: optionalText(500),
      })}
      defaults={{ rating: "", note: "" }}
      save="Save rating"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/purchase-orders/{orderId}/rating", {
            params: { path: { orderId: order.id } },
            body,
          }),
        );
        await onDone("The rating was saved. The vendor does not see it.");
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="rating"
            label="Goods, time and price together"
            empty="Choose one"
            options={[
              ["5", "5, very good"],
              ["4", "4, good"],
              ["3", "3, acceptable"],
              ["2", "2, poor"],
              ["1", "1, very poor"],
            ]}
          />
          <TextArea form={form} name="note" label="Note (optional)" rows={2} />
        </>
      )}
    </FormDialog>
  );
}
