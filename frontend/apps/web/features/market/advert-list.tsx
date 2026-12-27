"use client";

import { House, Search, Tag, Wrench } from "lucide-react";
import Link from "next/link";

import { Picture } from "@/components/picture";
import { Badge } from "@/components/ui";
import type { AdvertListItem } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { count, t } from "@/lib/language";

import { readPhoto } from "./data";
import { advertKinds, advertStates, price } from "./words";

const icons = {
  sell: Tag,
  give: Tag,
  wanted: Search,
  service: Wrench,
  rent_out: House,
  sell_home: House,
};

export function AdvertList({ rows, own = false }: { rows: AdvertListItem[]; own?: boolean }) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((advert) => {
        const Icon = icons[advert.kind];
        return (
          <li key={advert.id} className="flex gap-4 px-4 py-4 sm:px-6">
            {advert.photo_id ? (
              <Picture
                id={[advert.photo_id]}
                alt=""
                read={readPhoto(advert.photo_id)}
                className="size-20 shrink-0 rounded-md sm:size-24"
              />
            ) : (
              <span
                aria-hidden
                className="grid size-20 shrink-0 place-items-center rounded-md bg-primary-soft text-primary sm:size-24"
              >
                <Icon className="size-7" />
              </span>
            )}
            <div className="min-w-0 flex-1">
              <Link href={`/adverts/${advert.id}`} className="link text-lg break-words">
                {advert.title}
              </Link>
              <p className="font-medium">{price(advert)}</p>
              <p className="text-sm break-words text-muted-foreground">
                {[
                  advertKinds[advert.kind],
                  advert.unit_code,
                  own || (advert.by_office ? t("Recommended by the office") : advert.author),
                  formatDate(advert.created_at),
                ]
                  .filter((part) => typeof part === "string" && part)
                  .join(", ")}
              </p>
              {advert.status !== "open" && (
                <p className="font-medium">{advertStates[advert.status]}</p>
              )}
              {!!advert.reports && (
                <Badge attention>
                  {t("Reported by {homes}", { homes: count(advert.reports, "home", "homes") })}
                </Badge>
              )}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
