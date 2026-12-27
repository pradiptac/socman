"use client";

import { Plus } from "lucide-react";
import { useDeferredValue, useState } from "react";

import { Button, Empty, Field, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { t } from "@/lib/language";
import { RulesFirst } from "@/features/house-rules/rules";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { AdvertForm } from "./advert-form";
import { AdvertList } from "./advert-list";
import { useAdverts, useMarketRules } from "./data";
import { MarketTabs } from "./tabs";
import { advertKinds, lists, type Kind } from "./words";

const about = {
  things: {
    title: () => t("Buy and sell"),
    intro: () => t("Things that neighbours sell, give away or look for."),
    empty: () => t("Nobody offers anything at the moment."),
    write: () => t("Write an advert"),
  },
  services: {
    title: () => t("Local services"),
    intro: () => t("What neighbours can do for you, and who the office recommends."),
    empty: () => t("There are no services yet."),
    write: () => t("Offer a service"),
  },
  homes: {
    title: () => t("Homes"),
    intro: () => t("Homes in this society that their owners want to let or sell."),
    empty: () => t("No home is offered at the moment."),
    write: () => t("Offer your home"),
  },
  mine: {
    title: () => t("Your adverts"),
    intro: () => t("An advert stays for 30 days, and you can renew it."),
    empty: () => t("You have not written an advert yet."),
    write: () => t("Write an advert"),
  },
};

export function Adverts({ list }: { list: keyof typeof about }) {
  const { may } = useCurrent();
  const [writing, setWriting] = useState<"own" | "office">();
  const [kind, setKind] = useState<Kind>();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const rules = useMarketRules();
  const openNew = useOpenNew();
  const kinds = list === "mine" ? [] : lists[list];
  const adverts = useAdverts(
    list === "mine" ? { list: "mine" } : { kinds: kind ? [kind] : kinds, search },
  );
  const words = about[list];
  const writes = may("community.advert.create");
  // Somebody of the office can live here too, and then they do both.
  const recommends = list === "services" && may("community.advert.moderate");
  return (
    <>
      <MarketTabs />
      <PageHeader
        title={words.title()}
        intro={words.intro()}
        action={
          rules.data?.adverts_on && (
            <div className="flex flex-wrap gap-3">
              {recommends && (
                <Button
                  variant={writes ? "secondary" : "primary"}
                  onClick={() => setWriting("office")}
                >
                  <Plus aria-hidden />
                  {t("Recommend a service")}
                </Button>
              )}
              {writes && (
                <Button variant="primary" onClick={() => setWriting("own")}>
                  <Plus aria-hidden />
                  {words.write()}
                </Button>
              )}
            </div>
          )
        }
      />
      {rules.data?.adverts_on === false && (
        <p className="mb-6">{t("This society has turned adverts off.")}</p>
      )}
      {list !== "mine" && (
        <div className="mb-4 flex flex-wrap items-end gap-4">
          <Field label={t("Find")}>
            {(props) => (
              <input
                type="search"
                {...props}
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
              />
            )}
          </Field>
          {kinds.length > 1 && (
            <Field label={t("Show")}>
              {(props) => (
                <select
                  {...props}
                  value={kind ?? ""}
                  onChange={(event) => setKind((event.target.value || undefined) as Kind)}
                >
                  <option value="">{t("All of them")}</option>
                  {kinds.map((one) => (
                    <option key={one} value={one}>
                      {advertKinds[one]}
                    </option>
                  ))}
                </select>
              )}
            </Field>
          )}
        </div>
      )}
      <Loaded query={adverts}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{search || kind ? t("Nothing fits.") : words.empty()}</Empty>
            ) : (
              <AdvertList rows={rows} own={list === "mine"} />
            )}
            <LoadMore query={adverts} />
          </Panel>
        )}
      </Loaded>
      {writing && (
        <RulesFirst office={writing === "office"} onClose={() => setWriting(undefined)}>
          <AdvertForm
            kinds={list === "mine" ? undefined : lists[list]}
            byOffice={writing === "office"}
            onClose={() => setWriting(undefined)}
            onDone={(id) => openNew(`/adverts/${id}`)}
          />
        </RulesFirst>
      )}
    </>
  );
}
