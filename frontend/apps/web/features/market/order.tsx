"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import { Badge, Button, Facts, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { BlockDialog } from "@/features/house-rules/block";
import { api, call, type ShopOrder } from "@/lib/api/client";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { orderStates } from "./shop-data";
import { MarketTabs } from "./tabs";

type Step = Exclude<ShopOrder["can"][number], "block" | "declined">;

/** What each step is called, and what it means for the other one. */
const steps = {
  accepted: {
    button: () => t("Accept the order"),
    title: () => t("Accept this order?"),
    about: () => t("The buyer gets a message and counts on it."),
    done: () => t("The order was accepted."),
  },
  ready: {
    button: () => t("It is ready"),
    title: () => t("Is it ready?"),
    about: () => t("The buyer gets a message."),
    done: () => t("The buyer knows that it is ready."),
  },
  done: {
    button: () => t("It is finished"),
    title: () => t("Did they get it?"),
    about: () => t("The order is then finished. Whether it was paid is between you."),
    done: () => t("The order is finished."),
  },
  cancelled: {
    button: () => t("Cancel the order"),
    title: () => t("Cancel this order?"),
    about: () => t("The shop gets a message."),
    done: () => t("The order was cancelled."),
  },
} satisfies Record<Step, Record<string, () => string>>;

export function OrderDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const router = useRouter();
  const path = { params: { path: { shopOrderId: id } } };
  const query = useQuery({
    queryKey: ["shop-order", id],
    staleTime: 0,
    queryFn: async () => (await call(api.GET("/shop-orders/{shopOrderId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<
    { name: "declined" | "block" } | { name: "step"; step: Step }
  >();
  const move = (status: Step | "declined", reason: string | null) =>
    call(api.POST("/shop-orders/{shopOrderId}/status", { ...path, body: { status, reason } }));
  return (
    <>
      <MarketTabs />
      <Loaded query={query}>
        {(order) => {
          const amount = (minor: number) => formatMoney(minor, order.currency);
          const can = me.context.read_only ? [] : order.can;
          const next = can.filter((what): what is Step => what in steps);
          const other = order.sells ? order.buyer_name : order.owner_name;
          return (
            <>
              <p className="mb-4">
                <Link
                  href={order.sells ? "/shop-orders?list=shop" : "/shop-orders"}
                  className="link"
                >
                  {order.sells ? t("Orders of your shop") : t("What you ordered")}
                </Link>
              </p>
              <PageHeader
                title={t("Order {number}", { number: order.number })}
                intro={order.shop_name}
                action={
                  <div className="flex flex-wrap gap-3">
                    {can.includes("declined") && (
                      <Button onClick={() => show({ name: "declined" })}>
                        {t("Do not accept")}
                      </Button>
                    )}
                    {next.map((step, i) => (
                      <Button
                        key={step}
                        variant={i === 0 && step !== "cancelled" ? "primary" : "secondary"}
                        onClick={() => show({ name: "step", step })}
                      >
                        {steps[step].button()}
                      </Button>
                    ))}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-6">
                {order.reason && (
                  <Notice tone="warning">
                    <p className="font-semibold">{t("The shop could not accept it")}</p>
                    <p>{order.reason}</p>
                  </Notice>
                )}
                {!order.sells && order.status === "accepted" && (
                  <Notice>
                    {t("To change or cancel it now, speak to {name}.", { name: order.owner_name })}
                  </Notice>
                )}
                <Panel className="space-y-5 p-4 sm:p-6">
                  <Facts
                    items={[
                      [
                        t("Status"),
                        <Badge key="s" attention={order.sells && order.status === "placed"}>
                          {orderStates[order.status]}
                        </Badge>,
                      ],
                      order.sells
                        ? [t("Ordered by"), `${order.buyer_name}, ${order.unit_code}`]
                        : [t("Shop of"), order.owner_name],
                      [t("Ordered on"), formatDateTime(order.created_at)],
                      ...((order.wanted_on
                        ? [[t("For which day"), formatDay(order.wanted_on)]]
                        : []) as [string, string][]),
                      ...((order.note ? [[t("Note"), order.note]] : []) as [string, string][]),
                    ]}
                  />
                </Panel>
                <Panel>
                  <ul className="divide-y divide-border">
                    {order.lines.map((line) => (
                      <li
                        key={line.name + line.unit}
                        className="flex justify-between gap-6 px-4 py-3 sm:px-6"
                      >
                        <span className="break-words">
                          {line.quantity} × {line.name}
                          <span className="block text-sm text-muted-foreground">{line.unit}</span>
                        </span>
                        <span className="tabular-nums">
                          {amount(line.price_minor * line.quantity)}
                        </span>
                      </li>
                    ))}
                    <li className="flex justify-between gap-6 px-4 py-3 font-semibold sm:px-6">
                      <span>{t("Together")}</span>
                      <span className="tabular-nums">{amount(order.total_minor)}</span>
                    </li>
                  </ul>
                </Panel>
                <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
                  {!order.sells && (
                    <Link href={`/shops/${order.shop_id}`} className="link">
                      {t("Look at the shop")}
                    </Link>
                  )}
                  {can.includes("block") && (
                    <Button variant="quiet" onClick={() => show({ name: "block" })}>
                      {t("Block {name}", { name: other })}
                    </Button>
                  )}
                </div>
              </div>
              {open?.name === "step" && (
                <ActionDialog
                  title={steps[open.step].title()}
                  confirm={steps[open.step].button()}
                  tone={open.step === "cancelled" ? "danger" : "primary"}
                  onClose={close}
                  onSave={async () => {
                    await move(open.step, null);
                    await finish(steps[open.step].done());
                  }}
                >
                  <p>{steps[open.step].about()}</p>
                </ActionDialog>
              )}
              {open?.name === "declined" && (
                <ReasonDialog
                  title={t("Turn down this order?")}
                  confirm={t("Do not accept")}
                  onClose={close}
                  onSave={async (reason) => {
                    await move("declined", reason);
                    await finish(t("The order was turned down."));
                  }}
                >
                  <p>{t("The buyer reads your reason.")}</p>
                </ReasonDialog>
              )}
              {open?.name === "block" && (
                <BlockDialog
                  name={other}
                  of={{ shop_order_id: order.id }}
                  onClose={close}
                  onDone={() => router.replace("/shop-orders")}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
