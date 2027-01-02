"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call, type ShopListItem, type ShopOrderItem } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

export function useShops() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["shops", societyId],
    staleTime: 0,
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/shops", { params: { path: { societyId } } })))
        .data,
  });
}

export const readItemPhoto = (id: string) => () =>
  call(api.GET("/shop-items/{shopItemId}/photo", { params: { path: { shopItemId: id } } }));

export const shopStates: Record<ShopListItem["status"], string> = {
  get open() {
    return t("Open");
  },
  get unseen() {
    return t("Nobody sees it now");
  },
  get removed() {
    return t("Removed by the office");
  },
  get closed() {
    return t("Closed for good");
  },
};

export const orderStates: Record<ShopOrderItem["status"], string> = {
  get placed() {
    return t("Waits for the shop");
  },
  get accepted() {
    return t("Accepted");
  },
  get ready() {
    return t("Ready");
  },
  get done() {
    return t("Finished");
  },
  get declined() {
    return t("Not accepted");
  },
  get cancelled() {
    return t("Cancelled");
  },
};

/** "₹120 for a box of 6" */
export const priceOf = (item: { price_minor: number; unit: string }, currency: string) =>
  t("{price} for {unit}", { price: formatMoney(item.price_minor, currency), unit: item.unit });
