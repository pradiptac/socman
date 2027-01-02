"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  TextArea,
  Tick,
} from "@/components/forms";
import { Picture } from "@/components/picture";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { BlockDialog, ReportDialog } from "@/features/house-rules/block";
import { RulesFirst } from "@/features/house-rules/rules";
import { api, call, type Shop } from "@/lib/api/client";
import { minorUnits, optionalText, text } from "@/lib/forms";
import { formatDateTime, typedMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { OrderForm } from "./order-form";
import { priceOf, readItemPhoto, shopStates } from "./shop-data";
import { ShopForm } from "./shops";
import { MarketTabs } from "./tabs";
import { reportReasons } from "./words";

type Item = Shop["goods"][number];
type Open =
  | { name: "edit" | "close" | "orders" | "order" | "report" | "block" | "remove" | "keep" }
  | { name: "item"; item?: Item }
  | { name: "photo" | "drop"; item: Item };

export function ShopDetails({ id }: { id: string }) {
  const router = useRouter();
  const openNew = useOpenNew();
  const path = { params: { path: { shopId: id } } };
  const query = useQuery({
    queryKey: ["shop", id],
    staleTime: 0,
    queryFn: async () => (await call(api.GET("/shops/{shopId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  return (
    <>
      <MarketTabs />
      <Loaded query={query}>
        {(shop) => {
          const can = (what: Shop["can"][number]) => shop.can.includes(what);
          const edits = can("edit");
          return (
            <>
              <PageHeader
                title={shop.name}
                intro={shop.mine ? t("Your shop") : shop.owner}
                action={
                  <div className="flex flex-wrap gap-3">
                    {can("order") && (
                      <Button variant="primary" onClick={() => show({ name: "order" })}>
                        {t("Order something")}
                      </Button>
                    )}
                    {edits && (
                      <>
                        <Button onClick={() => show({ name: "edit" })}>{t("Edit")}</Button>
                        <Button onClick={() => show({ name: "orders" })}>
                          {shop.takes_orders ? t("Take no orders for now") : t("Take orders again")}
                        </Button>
                      </>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {shop.status !== "open" && (
                  <Notice tone={shop.status === "removed" ? "error" : undefined}>
                    <p className="font-semibold">{shopStates[shop.status]}</p>
                    {shop.removed_reason && <p>{shop.removed_reason}</p>}
                    {shop.status === "unseen" && shop.mine && (
                      <p>
                        {t("The society has turned small shops off, or you no longer live here.")}
                      </p>
                    )}
                  </Notice>
                )}
                {shop.status === "open" && !shop.takes_orders && (
                  <Notice>{t("This shop takes no orders now.")}</Notice>
                )}
                <Panel className="space-y-4 p-4 sm:p-6">
                  <Prose>{shop.about}</Prose>
                  {shop.terms && (
                    <div>
                      <h2 className="text-base font-semibold">{t("How you pay and get it")}</h2>
                      <Prose>{shop.terms}</Prose>
                    </div>
                  )}
                  {!shop.mine && (
                    <p className="text-sm text-muted-foreground">
                      {t(
                        "The society has not checked this shop. You settle the payment between you, and no money moves through this app.",
                      )}
                    </p>
                  )}
                  <div className="flex flex-wrap gap-3">
                    {shop.mine && (
                      <Link href="/shop-orders?list=shop" className="link">
                        {t("Orders of your shop")}
                      </Link>
                    )}
                    {can("report") && (
                      <Button variant="quiet" onClick={() => show({ name: "report" })}>
                        {t("Report it to the office")}
                      </Button>
                    )}
                    {can("block") && (
                      <Button variant="quiet" onClick={() => show({ name: "block" })}>
                        {t("Block {name}", { name: shop.owner })}
                      </Button>
                    )}
                    {can("close") && (
                      <Button variant="quiet" onClick={() => show({ name: "close" })}>
                        {t("Close the shop for good")}
                      </Button>
                    )}
                  </div>
                  {shop.reported && (
                    <p className="text-sm text-muted-foreground">
                      {t("You reported this shop. The office decides about it.")}
                    </p>
                  )}
                </Panel>
                <Section
                  title={t("What you can order")}
                  action={
                    edits && (
                      <Button onClick={() => show({ name: "item" })}>
                        <Plus aria-hidden />
                        {t("Add something")}
                      </Button>
                    )
                  }
                >
                  <Panel>
                    {shop.goods.length === 0 && (
                      <Empty>
                        {shop.mine
                          ? t("Add what you sell, each with its price.")
                          : t("There is nothing to order yet.")}
                      </Empty>
                    )}
                    <ul className="divide-y divide-border">
                      {shop.goods.map((item) => (
                        <li key={item.id} className="flex gap-4 px-4 py-4 sm:px-6">
                          {item.has_photo && (
                            <Picture
                              id={["shop-item", item.id]}
                              alt={item.name}
                              read={readItemPhoto(item.id)}
                              className="size-24 shrink-0 rounded-md object-cover sm:size-32"
                            />
                          )}
                          <div className="min-w-0 flex-1 space-y-1">
                            <h3 className="font-semibold break-words">
                              {item.name}{" "}
                              {!item.available && <Badge>{t("Not available now")}</Badge>}
                            </h3>
                            <p className="font-medium">{priceOf(item, shop.currency)}</p>
                            {item.about && <p className="break-words">{item.about}</p>}
                            {edits && (
                              <div className="flex flex-wrap gap-x-4">
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "item", item })}
                                >
                                  {t("Edit")}
                                  <span className="sr-only"> {item.name}</span>
                                </Button>
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "photo", item })}
                                >
                                  {item.has_photo ? t("Another photo") : t("Add a photo")}
                                  <span className="sr-only">: {item.name}</span>
                                </Button>
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "drop", item })}
                                >
                                  {t("Remove")}
                                  <span className="sr-only"> {item.name}</span>
                                </Button>
                              </div>
                            )}
                          </div>
                        </li>
                      ))}
                    </ul>
                  </Panel>
                </Section>
                {shop.reports !== null && (
                  <Section
                    title={t("Reports")}
                    action={
                      <>
                        {can("keep") && (
                          <Button onClick={() => show({ name: "keep" })}>
                            {shop.status === "removed" ? t("Show it again") : t("Nothing is wrong")}
                          </Button>
                        )}
                        {can("remove") && (
                          <Button variant="danger" onClick={() => show({ name: "remove" })}>
                            {t("Remove the shop")}
                          </Button>
                        )}
                      </>
                    }
                  >
                    <Panel>
                      {shop.report_list.length === 0 && (
                        <Empty>{t("Nobody has reported this shop.")}</Empty>
                      )}
                      <ul className="divide-y divide-border">
                        {shop.report_list.map((report) => (
                          <li key={`${report.created_at}${report.name}`} className="px-4 py-3">
                            <p className="flex flex-wrap items-center gap-2">
                              <span className="font-medium">{reportReasons[report.reason]}</span>
                              {report.decided && <Badge>{t("Looked at")}</Badge>}
                            </p>
                            {report.words && <Prose>{report.words}</Prose>}
                            <p className="text-sm text-muted-foreground">
                              {report.name}, {formatDateTime(report.created_at)}
                            </p>
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                )}
              </div>

              {open?.name === "order" && (
                <RulesFirst onClose={close}>
                  <OrderForm
                    shop={shop}
                    onClose={close}
                    onDone={(order) => openNew(`/shop-orders/${order}`)}
                  />
                </RulesFirst>
              )}
              {open?.name === "edit" && (
                <RulesFirst onClose={close}>
                  <ShopForm
                    shop={shop}
                    onClose={close}
                    onDone={() => finish(t("Changes saved."))}
                  />
                </RulesFirst>
              )}
              {open?.name === "item" && (
                <RulesFirst onClose={close}>
                  <ItemForm
                    shop={shop}
                    item={open.item}
                    onClose={close}
                    onDone={() => finish(open.item ? t("Changes saved.") : t("It was added."))}
                  />
                </RulesFirst>
              )}
              {open?.name === "orders" && (
                <ActionDialog
                  title={shop.takes_orders ? t("Take no orders for now?") : t("Take orders again?")}
                  confirm={shop.takes_orders ? t("Take no orders for now") : t("Take orders again")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.PATCH("/shops/{shopId}", {
                        ...path,
                        body: {
                          name: shop.name,
                          about: shop.about,
                          terms: shop.terms,
                          takes_orders: !shop.takes_orders,
                          version: shop.version,
                        },
                      }),
                    );
                    await finish(t("Changes saved."));
                  }}
                >
                  <p>
                    {shop.takes_orders
                      ? t("Neighbours still see your shop. The orders that you have stay.")
                      : t("Neighbours can order from now on.")}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "photo" && (
                <FileDialog
                  title={t("Photo of {name}", { name: open.item.name })}
                  save={t("Add a photo")}
                  kind="photo"
                  onClose={close}
                  onSend={async (form) => {
                    await call(
                      api.PUT("/shop-items/{shopItemId}/photo", {
                        params: { path: { shopItemId: open.item.id } },
                        body: { file: "" },
                        bodySerializer: () => form,
                      }),
                    );
                    await finish(t("The photo was added."));
                  }}
                >
                  <p>{t("All neighbours see it. Where it was taken is removed.")}</p>
                </FileDialog>
              )}
              {open?.name === "drop" && (
                <ActionDialog
                  title={t("Remove {name}?", { name: open.item.name })}
                  confirm={t("Remove")}
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.DELETE("/shop-items/{shopItemId}", {
                        params: { path: { shopItemId: open.item.id } },
                      }),
                    );
                    await finish(t("It was removed."));
                  }}
                >
                  <p>{t("Nobody can order it any more. Orders that you have stay.")}</p>
                </ActionDialog>
              )}
              {open?.name === "close" && (
                <ActionDialog
                  title={t("Close the shop for good?")}
                  confirm={t("Close the shop for good")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/shops/{shopId}/close", path));
                    router.replace("/shops");
                  }}
                >
                  <p>
                    {t(
                      "Orders that are open are turned down, and the buyers get a message. You can open a new shop later.",
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "report" && (
                <ReportDialog
                  onClose={close}
                  onSave={async (body) => {
                    await call(api.POST("/shops/{shopId}/report", { ...path, body }));
                    await finish(t("The office was told."));
                  }}
                >
                  <p>{t("The office sees that it was you. The shop does not.")}</p>
                </ReportDialog>
              )}
              {open?.name === "block" && (
                <BlockDialog
                  name={shop.owner}
                  of={{ shop_id: shop.id }}
                  onClose={close}
                  onDone={() => router.replace("/shops")}
                />
              )}
              {open?.name === "remove" && (
                <ReasonDialog
                  title={t("Remove the shop?")}
                  confirm={t("Remove the shop")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(api.POST("/shops/{shopId}/remove", { ...path, body: { reason } }));
                    await finish(t("The shop was removed."));
                  }}
                >
                  <p>
                    {t(
                      "Nobody sees it any more, and its open orders are turned down. The owner reads your reason.",
                    )}
                  </p>
                </ReasonDialog>
              )}
              {open?.name === "keep" && (
                <ActionDialog
                  title={shop.status === "removed" ? t("Show it again?") : t("Is nothing wrong?")}
                  confirm={shop.status === "removed" ? t("Show it again") : t("Nothing is wrong")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/shops/{shopId}/keep", path));
                    await finish(t("The shop can be seen, and the reports are settled."));
                  }}
                >
                  <p>{t("The reports so far no longer count.")}</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function ItemForm({
  shop,
  item,
  onClose,
  onDone,
}: {
  shop: Shop;
  item?: Item;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const form = z.object({
    name: text(80),
    about: optionalText(500),
    price_minor: z.string().transform((typed, ctx) => {
      // Something can be free, but not by leaving the field empty.
      const amount = minorUnits(typed, shop.currency);
      if (typed.trim() && amount != null) return amount;
      ctx.addIssue({ code: "custom", message: t("Enter a price, such as 120.") });
      return z.NEVER;
    }),
    unit: text(40),
    available: z.boolean(),
  });
  return (
    <FormDialog
      title={item ? t("Edit {name}", { name: item.name }) : t("Add something")}
      schema={form}
      defaults={{
        name: item?.name ?? "",
        about: item?.about ?? "",
        price_minor: item ? typedMoney(item.price_minor, shop.currency) : "",
        unit: item?.unit ?? "",
        available: item?.available ?? true,
      }}
      save={item ? t("Save changes") : t("Add")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          item
            ? api.PATCH("/shop-items/{shopItemId}", {
                params: { path: { shopItemId: item.id } },
                body,
              })
            : api.POST("/shops/{shopId}/items", { params: { path: { shopId: shop.id } }, body }),
        );
        await onDone();
      }}
    >
      {(fields) => (
        <>
          <Input form={fields} name="name" label={t("What it is")} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={fields}
              name="price_minor"
              inputMode="decimal"
              label={t("Price in {currency}", { currency: shop.currency })}
            />
            <Input
              form={fields}
              name="unit"
              label={t("The price is for")}
              hint={t("Such as: 1 jar, or a box of 6.")}
            />
          </div>
          <TextArea
            form={fields}
            name="about"
            label={t("More about it (optional)")}
            hint={t("For food, say what is in it.")}
            rows={3}
          />
          <Tick form={fields} name="available" label={t("Can be ordered now")} />
        </>
      )}
    </FormDialog>
  );
}
