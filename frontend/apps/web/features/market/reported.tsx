"use client";

import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, TextArea, Tick } from "@/components/forms";
import {
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { AdvertList } from "./advert-list";
import { useAdverts, useMarketRules } from "./data";
import { useShops } from "./shop-data";
import { ShopList } from "./shops";
import { MarketTabs } from "./tabs";

const settings = z.object({
  adverts_on: z.boolean(),
  shops_on: z.boolean(),
  rules: optionalText(5000),
  own_words: z.string().transform((text) =>
    text
      .split(/[\s,;]+/)
      .filter(Boolean)
      .slice(0, 201),
  ),
});

/** What the office has to look at, and what it wants to see in adverts. */
export function ReportedAdverts() {
  const { may, societyId } = useCurrent();
  const rules = useMarketRules();
  const reported = useAdverts({ list: "reported" });
  const [seesRemoved, setSeesRemoved] = useState(false);
  const { open, done, show, close, finish } = useDialogs<{ name: "rules" }>();
  return (
    <>
      <MarketTabs />
      <PageHeader
        title="Reported adverts"
        intro="Three homes hide an advert until you have looked at it. Nobody decides about their own."
      />
      <Done message={done} />
      <div className="space-y-10">
        <Loaded query={reported}>
          {(rows) => (
            <Panel>
              {rows.length === 0 ? (
                <Empty>Nobody has reported an advert.</Empty>
              ) : (
                <AdvertList rows={rows} />
              )}
              <LoadMore query={reported} />
            </Panel>
          )}
        </Loaded>
        <Section
          title="Rules for adverts"
          action={
            may("community.advert.moderate") && (
              <Button onClick={() => show({ name: "rules" })}>Change the rules</Button>
            )
          }
        >
          <Loaded query={rules}>
            {(now) => (
              <Panel className="space-y-2 p-4 sm:p-6">
                <p className="font-medium">
                  {now.adverts_on ? "Residents can write adverts." : "Adverts are turned off."}
                </p>
                <p>
                  {now.shops_on
                    ? "Residents can open small shops and take orders."
                    : "Small shops are turned off."}
                </p>
                {now.rules ? (
                  <Prose>{now.rules}</Prose>
                ) : (
                  <p className="text-muted-foreground">
                    There are no rules yet. Write what your society does not want to see.
                  </p>
                )}
                {now.own_words.length > 0 && (
                  <p className="text-muted-foreground">
                    Not allowed besides common swear words: {now.own_words.join(", ")}
                  </p>
                )}
                {open && (
                  <FormDialog
                    title="Rules for adverts"
                    schema={settings}
                    defaults={{
                      adverts_on: now.adverts_on,
                      shops_on: now.shops_on,
                      rules: now.rules ?? "",
                      own_words: now.own_words.join("\n"),
                    }}
                    save="Save changes"
                    onClose={close}
                    onSave={async (body) => {
                      await call(
                        api.PUT("/societies/{societyId}/community-settings", {
                          params: { path: { societyId } },
                          body,
                        }),
                      );
                      await finish("The rules were saved.");
                    }}
                  >
                    {(form) => (
                      <>
                        <Tick
                          form={form}
                          name="adverts_on"
                          label="Residents can write adverts"
                          hint="When this is off, nobody sees any adverts."
                        />
                        <Tick
                          form={form}
                          name="shops_on"
                          label="Residents can open small shops"
                          hint="Neighbours order there, and pay the shop themselves. When this is off, nobody sees any shops."
                        />
                        <TextArea
                          form={form}
                          name="rules"
                          label="Rules (optional)"
                          hint="Everyone reads them while writing an advert."
                          rows={5}
                        />
                        <TextArea
                          form={form}
                          name="own_words"
                          label="Words that nobody may write (optional)"
                          hint="One on each line, up to 200. Common swear words are refused already. This also counts for messages, group notices and group polls."
                          rows={4}
                        />
                      </>
                    )}
                  </FormDialog>
                )}
              </Panel>
            )}
          </Loaded>
        </Section>
        <ShopsToLookAt />
        <Section
          title="Removed adverts"
          action={
            !seesRemoved && (
              <Button onClick={() => setSeesRemoved(true)}>Show removed adverts</Button>
            )
          }
        >
          {seesRemoved ? (
            <Removed />
          ) : (
            <p className="text-muted-foreground">You can show them again if you were wrong.</p>
          )}
        </Section>
      </div>
    </>
  );
}

/** Every shop can be opened under "Small shops". Here are those that need the office. */
function ShopsToLookAt() {
  const shops = useShops();
  return (
    <Section title="Small shops that were reported or removed">
      <Loaded query={shops}>
        {({ items }) => {
          const rows = items.filter((shop) => shop.reports || shop.status === "removed");
          return (
            <Panel>
              {rows.length === 0 ? <Empty>There is none.</Empty> : <ShopList rows={rows} />}
            </Panel>
          );
        }}
      </Loaded>
    </Section>
  );
}

function Removed() {
  const removed = useAdverts({ list: "removed" });
  return (
    <Loaded query={removed}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? <Empty>No advert was removed.</Empty> : <AdvertList rows={rows} />}
          <LoadMore query={removed} />
        </Panel>
      )}
    </Loaded>
  );
}
