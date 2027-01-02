"use client";

import { Plus, Store } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, TextArea } from "@/components/forms";
import { Picture } from "@/components/picture";
import { Badge, Button, Empty, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { RulesFirst } from "@/features/house-rules/rules";
import { api, call, type Shop, type ShopListItem } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { useMarketRules } from "./data";
import { readItemPhoto, shopStates, useShops } from "./shop-data";
import { MarketTabs } from "./tabs";

/** Neighbours who sell food or crafts, and take orders. */
export function Shops() {
  const { me } = useCurrent();
  const [opening, setOpening] = useState(false);
  const rules = useMarketRules();
  const shops = useShops();
  const openNew = useOpenNew();
  return (
    <>
      <MarketTabs />
      <PageHeader
        title={t("Small shops")}
        intro={t(
          "Food, crafts and more that neighbours make. You order here and pay them yourself.",
        )}
        action={
          shops.data?.can_open &&
          !me.context.read_only && (
            <Button variant="primary" onClick={() => setOpening(true)}>
              <Plus aria-hidden />
              {t("Open your shop")}
            </Button>
          )
        }
      />
      {rules.data?.shops_on === false && (
        <div className="mb-6">
          <Notice>{t("This society has turned small shops off.")}</Notice>
        </div>
      )}
      <Loaded query={shops}>
        {({ items }) => (
          <Panel>
            {items.length === 0 ? (
              <Empty>{t("No neighbour has a shop yet.")}</Empty>
            ) : (
              <ShopList rows={items} />
            )}
          </Panel>
        )}
      </Loaded>
      {opening && (
        <RulesFirst onClose={() => setOpening(false)}>
          <ShopForm onClose={() => setOpening(false)} onDone={(id) => openNew(`/shops/${id}`)} />
        </RulesFirst>
      )}
    </>
  );
}

export function ShopList({ rows }: { rows: ShopListItem[] }) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((shop) => (
        <li key={shop.id} className="flex gap-4 px-4 py-4 sm:px-6">
          {shop.photo_item_id ? (
            <Picture
              id={["shop-item", shop.photo_item_id]}
              alt=""
              read={readItemPhoto(shop.photo_item_id)}
              className="size-20 shrink-0 rounded-md object-cover sm:size-24"
            />
          ) : (
            <span
              aria-hidden
              className="grid size-20 shrink-0 place-items-center rounded-md bg-primary-soft text-primary sm:size-24"
            >
              <Store className="size-7" />
            </span>
          )}
          <div className="min-w-0 flex-1">
            <Link href={`/shops/${shop.id}`} className="link text-lg break-words">
              {shop.name}
            </Link>
            <p className="line-clamp-2 break-words">{shop.about}</p>
            <p className="text-sm break-words text-muted-foreground">
              {shop.mine ? t("Your shop") : shop.owner}
              {", "}
              {count(shop.items, t("thing to order"), t("things to order"))}
            </p>
            {shop.status !== "open" && <p className="font-medium">{shopStates[shop.status]}</p>}
            {shop.status === "open" && !shop.takes_orders && (
              <Badge>{t("Takes no orders now")}</Badge>
            )}
            {!!shop.reports && (
              <Badge attention>
                {t("Reported by {homes}", { homes: count(shop.reports, "person", "people") })}
              </Badge>
            )}
          </div>
        </li>
      ))}
    </ul>
  );
}

const shopForm = z.object({ name: text(80), about: text(2000), terms: optionalText(1000) });

/** Opens a shop, or changes what it says about itself. */
export function ShopForm({
  shop,
  onClose,
  onDone,
}: {
  shop?: Shop;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={shop ? t("Edit your shop") : t("Open your shop")}
      schema={shopForm}
      defaults={{ name: shop?.name ?? "", about: shop?.about ?? "", terms: shop?.terms ?? "" }}
      save={shop ? t("Save changes") : t("Open the shop")}
      onClose={onClose}
      onSave={async (body) => {
        if (shop) {
          await call(
            api.PATCH("/shops/{shopId}", {
              params: { path: { shopId: shop.id } },
              body: { ...body, takes_orders: shop.takes_orders, version: shop.version },
            }),
          );
          return onDone(shop.id);
        }
        const { data } = await call(
          api.POST("/societies/{societyId}/shops", { params: { path: { societyId } }, body }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          {!shop && (
            <p>
              {t(
                "All neighbours see it, with your name. Ask the authorities yourself whether you need a licence, such as for food.",
              )}
            </p>
          )}
          <Input
            form={form}
            name="name"
            label={t("Name of the shop")}
            hint={t("Such as: Pickles from B wing.")}
          />
          <TextArea form={form} name="about" label={t("What you make or sell")} rows={4} />
          <TextArea
            form={form}
            name="terms"
            label={t("How people pay and get it (optional)")}
            hint={t("Such as: UPI or cash when you bring it. Order a day before.")}
            rows={3}
          />
        </>
      )}
    </FormDialog>
  );
}
