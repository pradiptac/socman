"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, ReasonDialog, Select } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { Amounts } from "@/features/finance/sheet";
import {
  api,
  call,
  type Club,
  type ClubDish,
  type ClubFacility,
  type ClubOrder,
  type ClubOrderItem,
} from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDateTime, formatMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { useFacilities, useMenu } from "./data";
import { InClub, useMayIn } from "./frame";
import { MemberField, type PickedMember } from "./member-field";
import { sections } from "./menu";

export function Orders({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <OrderList club={club} />}</InClub>;
}

function OrderList({ club }: { club: Club }) {
  const mayIn = useMayIn(club);
  const openNew = useOpenNew();
  const [all, setAll] = useState(false);
  const facilities = useFacilities(club.id);
  const { open, show, close } = useDialogs<{ name: "add"; restaurant: ClubFacility }>();
  const orders = usePages(["club-orders", club.id, all], (cursor) =>
    call(
      api.GET("/clubs/{clubId}/orders", {
        params: { path: { clubId: club.id }, query: { cursor, open: all ? undefined : true } },
      }),
    ),
  );
  const restaurants = (facilities.data ?? []).filter(
    (facility) => facility.kind === "restaurant" && facility.status === "active",
  );
  return (
    <>
      <PageHeader
        title="Orders"
        action={
          mayIn("club.order.manage") && (
            <div className="flex flex-wrap gap-3">
              {restaurants.map((restaurant) => (
                <Button
                  key={restaurant.id}
                  variant="primary"
                  onClick={() => show({ name: "add", restaurant })}
                >
                  Take an order{restaurants.length > 1 && ` in ${restaurant.name}`}
                </Button>
              ))}
            </div>
          )
        }
      />
      {facilities.data && restaurants.length === 0 && (
        <div className="mb-6">
          <Notice>The club has no restaurant yet. A manager adds one under “Settings”.</Notice>
        </div>
      )}
      <Loaded query={orders}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{all ? "There is no order yet." : "No order is open."}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((order) => (
                  <OrderRow key={order.id} order={order} currency={club.currency} />
                ))}
              </ul>
            )}
            <LoadMore query={orders} words="Show earlier orders" />
          </Panel>
        )}
      </Loaded>
      <p className="mt-4">
        <Button variant="quiet" onClick={() => setAll(!all)}>
          {all ? "Show only open orders" : "Show all orders"}
        </Button>
      </p>
      {open && (
        <OrderForm
          clubId={club.id}
          restaurant={open.restaurant}
          currency={club.currency}
          onClose={close}
          onDone={(orderId) => openNew(`/orders/${orderId}`)}
        />
      )}
    </>
  );
}

const orderState = (order: Pick<ClubOrderItem, "status" | "open_minor">): [string, boolean] => {
  if (order.status === "open") return ["Open", true];
  if (order.status === "cancelled") return ["Cancelled", false];
  return order.open_minor > 0 ? ["Not paid yet", true] : ["Paid", false];
};

function OrderRow({ order, currency }: { order: ClubOrderItem; currency: string }) {
  const [words, attention] = orderState(order);
  return (
    <li className="grid items-center gap-x-6 gap-y-1 px-4 py-3 sm:grid-cols-[1fr_auto_8rem] sm:px-6">
      <span>
        <Link href={`/orders/${order.id}`} className="link">
          {order.table ?? "To take away"}, {order.customer}
        </Link>
        <span className="block text-sm text-muted-foreground">
          {[
            order.member_number && `Member ${order.member_number}`,
            formatDateTime(order.created_at),
          ]
            .filter(Boolean)
            .join(", ")}
        </span>
      </span>
      <span>
        <Badge attention={attention}>{words}</Badge>
      </span>
      <span className="amount text-lg">{formatMoney(order.total_minor, currency)}</span>
    </li>
  );
}

const ordered = (counts: Record<string, number>) =>
  Object.entries(counts)
    .filter(([, quantity]) => quantity > 0)
    .map(([menu_item_id, quantity]) => ({ menu_item_id, quantity }));

const orderForm = z
  .object({
    resource_id: z.string().transform((value) => value || null),
    who: z.enum(["member", "guest"]),
    member: z.custom<PickedMember | null>(),
    customer_name: optionalText(120),
    note: optionalText(300),
    counts: z
      .custom<Record<string, number>>()
      .refine((counts) => ordered(counts).length > 0, "Add something to the order."),
  })
  .refine((values) => values.who === "guest" || values.member, {
    path: ["member"],
    message: "Choose the member.",
  });

/** Takes an order, or changes one that is not billed yet. */
function OrderForm({
  clubId,
  restaurant,
  currency,
  order,
  onClose,
  onDone,
}: {
  clubId: string;
  restaurant: ClubFacility;
  currency: string;
  order?: ClubOrder;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const menu = useMenu(restaurant.id);
  if (!menu.data) return null;
  // What was ordered keeps its price, and stays in the list when it is sold out or off the menu.
  const kept: ClubDish[] = (order?.items ?? []).map((item) => ({
    id: item.menu_item_id,
    section: menu.data.find((dish) => dish.id === item.menu_item_id)?.section ?? "Ordered before",
    name: item.name,
    price_minor: item.price_minor,
    description: null,
    status: "active",
    version: 0,
  }));
  const dishes = [
    ...menu.data.map((dish) => kept.find((item) => item.id === dish.id) ?? dish),
    ...kept.filter((item) => !menu.data.some((dish) => dish.id === item.id)),
  ].filter((dish) => dish.status === "active");
  const price = (id: string) => dishes.find((dish) => dish.id === id)?.price_minor ?? 0;
  const tables = restaurant.resources.filter(
    (table) => table.status === "active" || table.id === order?.resource_id,
  );
  return (
    <FormDialog
      title={order ? "Change the order" : "Take an order"}
      schema={orderForm}
      defaults={{
        resource_id: order ? (order.resource_id ?? "") : "",
        who: order && !order.membership_id ? "guest" : "member",
        customer_name: order?.customer_name ?? "",
        note: order?.note ?? "",
        member: order?.membership_id
          ? {
              id: order.membership_id,
              name: order.customer,
              about: `member ${order.member_number}`,
            }
          : null,
        counts: Object.fromEntries(
          order?.items.map((item) => [item.menu_item_id, item.quantity]) ?? [],
        ),
      }}
      save={order ? "Save changes" : "Take the order"}
      onClose={onClose}
      onSave={async ({ who, member, counts, ...values }, key) => {
        const body = {
          ...values,
          items: ordered(counts),
          membership_id: who === "member" ? member!.id : null,
          customer_name: who === "guest" ? values.customer_name : null,
        };
        if (order) {
          await call(
            api.PUT("/orders/{orderId}", {
              params: { path: { orderId: order.id } },
              body: { ...body, version: order.version },
            }),
          );
          return onDone(order.id);
        }
        const { data } = await call(
          api.POST("/facilities/{facilityId}/orders", {
            params: {
              path: { facilityId: restaurant.id },
              header: { "Idempotency-Key": key },
            },
            body,
          }),
        );
        return onDone(data.id);
      }}
    >
      {(form) => {
        const { errors, isSubmitted } = form.formState;
        const counts = form.watch("counts");
        const set = (field: "member" | "counts", value: PickedMember | null | typeof counts) =>
          form.setValue(field, value, { shouldValidate: isSubmitted });
        const total = ordered(counts).reduce(
          (sum, item) => sum + item.quantity * price(item.menu_item_id),
          0,
        );
        return (
          <>
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Select
                form={form}
                name="resource_id"
                label="Table"
                empty="To take away"
                options={tables.map((table) => [table.id!, table.name])}
              />
              <Select
                form={form}
                name="who"
                label="Who pays"
                options={[
                  ["member", "A member"],
                  ["guest", "Someone else"],
                ]}
              />
            </div>
            {form.watch("who") === "member" ? (
              <MemberField
                clubId={clubId}
                value={form.watch("member")}
                error={errors.member?.message as string | undefined}
                onChange={(member) => set("member", member)}
              />
            ) : (
              <Input form={form} name="customer_name" label="Name (optional)" />
            )}
            {dishes.length === 0 && <p>There is nothing on the menu.</p>}
            {sections(dishes).map(([name, list]) => (
              <fieldset key={name}>
                <legend className="font-semibold">{name}</legend>
                {list.map((dish) => (
                  <Dish
                    key={dish.id}
                    dish={dish}
                    currency={currency}
                    count={counts[dish.id] ?? 0}
                    onChange={(n) => set("counts", { ...counts, [dish.id]: Math.max(0, n) })}
                  />
                ))}
              </fieldset>
            ))}
            <Input form={form} name="note" label="Note (optional)" />
            <p className="text-xl font-semibold" aria-live="polite">
              {formatMoney(total, currency)}
            </p>
            <FormError message={errors.counts?.message as string | undefined} />
          </>
        );
      }}
    </FormDialog>
  );
}
function Dish({
  dish,
  currency,
  count,
  onChange,
}: {
  dish: ClubDish;
  currency: string;
  count: number;
  onChange: (count: number) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-4 border-t border-border py-1">
      <span className="min-w-0">
        {dish.name}
        <span className="block text-sm text-muted-foreground">
          {formatMoney(dish.price_minor, currency)}
        </span>
      </span>
      <span className="flex items-center gap-1">
        {count > 0 && (
          <Button aria-label={`One ${dish.name} less`} onClick={() => onChange(count - 1)}>
            −
          </Button>
        )}
        <output
          aria-label={`Number of ${dish.name}`}
          className={`min-w-9 text-center text-lg tabular-nums ${count ? "font-semibold" : "text-muted-foreground"}`}
        >
          {count}
        </output>
        <Button aria-label={`One ${dish.name} more`} onClick={() => onChange(count + 1)}>
          +
        </Button>
      </span>
    </div>
  );
}

export function OrderDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<{ name: "edit" | "bill" | "cancel" }>();
  const params = { path: { orderId: id } };
  const query = useQuery({
    queryKey: ["club-order", id],
    queryFn: async () => (await call(api.GET("/orders/{orderId}", { params }))).data,
  });
  return (
    <Loaded query={query}>
      {(order) => (
        <InClub id={order.club_id}>
          {(club) => (
            <Order
              {...{ club, order, open, done, show, close, finish }}
              onBill={() =>
                call(
                  api.POST("/orders/{orderId}/bill", { params, body: { version: order.version } }),
                )
              }
              onCancel={(reason) =>
                call(api.POST("/orders/{orderId}/cancel", { params, body: { reason } }))
              }
            />
          )}
        </InClub>
      )}
    </Loaded>
  );
}

function Order({
  club,
  order,
  open,
  done,
  show,
  close,
  finish,
  onBill,
  onCancel,
}: {
  club: Club;
  order: ClubOrder;
  onBill: () => Promise<unknown>;
  onCancel: (reason: string) => Promise<unknown>;
} & ReturnType<typeof useDialogs<{ name: "edit" | "bill" | "cancel" }>>) {
  const mayIn = useMayIn(club);
  const facilities = useFacilities(club.id);
  const restaurant = facilities.data?.find((facility) => facility.id === order.facility_id);
  const money = (minor: number) => formatMoney(minor, order.currency);
  const [words, attention] = orderState(order);
  return (
    <>
      <PageHeader
        title={`${order.table ?? "To take away"}, ${order.customer}`}
        intro={order.restaurant}
        action={
          mayIn("club.order.manage") &&
          order.status === "open" && (
            <div className="flex flex-wrap gap-3">
              <Button onClick={() => show({ name: "cancel" })}>Cancel the order</Button>
              <Button onClick={() => show({ name: "edit" })}>Change the order</Button>
              <Button variant="primary" onClick={() => show({ name: "bill" })}>
                Make the bill
              </Button>
            </div>
          )
        }
      />
      <Done message={done} />
      <div className="max-w-3xl space-y-10">
        <Panel className="space-y-5 p-6">
          <Facts
            items={[
              [
                "Status",
                <Badge key="s" attention={attention}>
                  {words}
                </Badge>,
              ],
              ["Taken", `${formatDateTime(order.created_at)}, ${order.taken_by}`],
              ...((order.member_number ? [["Member", String(order.member_number)]] : []) as [
                string,
                string,
              ][]),
            ]}
          />
          {order.note && <p className="break-words">{order.note}</p>}
          {order.reason && <p>Cancelled: {order.reason}</p>}
          {order.bill_id && (
            <p>
              <Link href={`/club-bills/${order.bill_id}`} className="link">
                Bill {order.bill_number}
                {order.open_minor > 0 && `, ${money(order.open_minor)} to pay`}
              </Link>
            </p>
          )}
        </Panel>
        <Section title="Ordered">
          <Panel className="px-6 py-3">
            <Amounts
              rows={[
                ...order.items.map((item) => ({
                  label: `${item.quantity} × ${item.name}`,
                  amount: money(item.quantity * item.price_minor),
                })),
                { label: "Total", amount: money(order.total_minor), strong: true },
              ]}
            />
          </Panel>
        </Section>
      </div>
      {open?.name === "edit" && restaurant && (
        <OrderForm
          clubId={club.id}
          restaurant={restaurant}
          currency={order.currency}
          order={order}
          onClose={close}
          onDone={() => finish("The order was changed.")}
        />
      )}
      {open?.name === "bill" && (
        <ActionDialog
          title={`Make the bill of ${money(order.total_minor)}?`}
          confirm="Make the bill"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await onBill();
            await finish("The bill is made. Open it to record the payment.");
          }}
        >
          <p>
            After this the order can no longer be changed.
            {order.membership_id && " The member can also pay it later."}
          </p>
        </ActionDialog>
      )}
      {open?.name === "cancel" && (
        <ReasonDialog
          title="Cancel this order?"
          confirm="Cancel the order"
          onClose={close}
          onSave={async (reason) => {
            await onCancel(reason);
            await finish("The order was cancelled.");
          }}
        />
      )}
    </>
  );
}
