"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";

import { Badge, Empty, Field, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDate, formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { orderStates, useShops } from "./shop-data";
import { MarketTabs } from "./tabs";

/** What somebody ordered, and what others ordered from them. */
export function ShopOrders() {
  const { societyId } = useCurrent();
  const asked = useSearchParams().get("list") === "shop";
  const [list, setList] = useState<"mine" | "shop">(asked ? "shop" : "mine");
  const [onlyOpen, setOnlyOpen] = useState(false);
  const shops = useShops();
  const sells = asked || shops.data?.items.some((shop) => shop.mine);
  const orders = usePages(["shop-orders", societyId, list, onlyOpen], (cursor) =>
    call(
      api.GET("/societies/{societyId}/shop-orders", {
        params: {
          path: { societyId },
          query: { cursor, limit: 30, list, open: onlyOpen || undefined },
        },
      }),
    ),
  );
  return (
    <>
      <MarketTabs />
      <PageHeader
        title={t("Orders")}
        intro={t("Only the shop and the buyer see an order. The office does not.")}
      />
      <div className="mb-4 flex flex-wrap items-end gap-x-6 gap-y-3">
        {sells && (
          <Field label={t("Show")}>
            {(props) => (
              <select
                {...props}
                value={list}
                onChange={(event) => setList(event.target.value as typeof list)}
              >
                <option value="mine">{t("What you ordered")}</option>
                <option value="shop">{t("Orders of your shop")}</option>
              </select>
            )}
          </Field>
        )}
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            className="size-5"
            checked={onlyOpen}
            onChange={(event) => setOnlyOpen(event.target.checked)}
          />
          {t("Only those that are not finished")}
        </label>
      </div>
      <Loaded query={orders}>
        {(rows) => (
          <Panel>
            {rows.length === 0 && (
              <Empty>
                {list === "shop" ? (
                  t("There are no orders.")
                ) : (
                  <>
                    {t("You have ordered nothing.")}{" "}
                    <Link href="/shops" className="link">
                      {t("Look at the shops")}
                    </Link>
                  </>
                )}
              </Empty>
            )}
            <ul className="divide-y divide-border">
              {rows.map((order) => (
                <li
                  key={order.id}
                  className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-3 sm:px-6"
                >
                  <div className="min-w-0">
                    <Link href={`/shop-orders/${order.id}`} className="link break-words">
                      {order.what}
                    </Link>
                    <p className="text-sm break-words text-muted-foreground">
                      {[
                        t("Number {n}", { n: order.number }),
                        list === "shop"
                          ? `${order.buyer_name}, ${order.unit_code}`
                          : order.shop_name,
                        order.wanted_on
                          ? t("for {day}", { day: formatDay(order.wanted_on) })
                          : formatDate(order.created_at),
                      ].join(", ")}
                    </p>
                  </div>
                  <div className="flex items-center gap-4">
                    <Badge attention={list === "shop" && order.status === "placed"}>
                      {orderStates[order.status]}
                    </Badge>
                    <span className="font-medium tabular-nums">
                      {formatMoney(order.total_minor, order.currency)}
                    </span>
                  </div>
                </li>
              ))}
            </ul>
            <LoadMore query={orders} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
