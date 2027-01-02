"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Done, FormDialog, ReasonDialog, TextArea } from "@/components/forms";
import { Picture } from "@/components/picture";
import {
  Badge,
  Button,
  Dialog,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { BlockDialog, ReportDialog } from "@/features/house-rules/block";
import { RulesFirst } from "@/features/house-rules/rules";
import { api, call, type Advert } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate, formatDateTime, formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { AdvertForm } from "./advert-form";
import { readPhoto } from "./data";
import { MarketTabs } from "./tabs";
import { advertKinds, advertStates, price, reportReasons } from "./words";

const maxPhotos = 5;

const list = (advert: Advert) => (advert.kind === "service" ? "/services" : "/adverts");

type Open =
  | { name: "edit" | "end" | "renew" | "answer" | "report" | "block" | "remove" | "keep" | "photo" }
  | { name: "drop"; photo: string };

export function AdvertDetails({ id }: { id: string }) {
  const router = useRouter();
  const path = { params: { path: { advertId: id } } };
  const query = useQuery({
    queryKey: ["advert", id],
    queryFn: async () => (await call(api.GET("/adverts/{advertId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  return (
    <>
      <MarketTabs />
      <Loaded query={query}>
        {(advert) => {
          const can = (what: Advert["can"][number]) => advert.can.includes(what);
          return (
            <>
              <PageHeader title={advert.title} intro={advertKinds[advert.kind]} />
              <Done message={done} />
              <div className="space-y-10">
                {advert.status !== "open" && (
                  <Notice tone={advert.status === "removed" ? "error" : undefined}>
                    <p className="font-semibold">{advertStates[advert.status]}</p>
                    {advert.removed_reason && <p>{advert.removed_reason}</p>}
                    {advert.status === "unseen" && advert.mine && (
                      <p>
                        {t(
                          "The society has turned adverts off, or you are no longer the one who can offer this.",
                        )}
                      </p>
                    )}
                    {advert.status === "hidden" && advert.mine && (
                      <p>
                        {t(
                          "Several homes reported it. You are told as soon as the office has looked.",
                        )}
                      </p>
                    )}
                  </Notice>
                )}
                <Panel className="space-y-6 p-4 sm:p-6">
                  <p className="text-2xl font-semibold">{price(advert)}</p>
                  <Prose>{advert.body}</Prose>
                  <AdvertPhotos
                    advert={advert}
                    onAdd={() => show({ name: "photo" })}
                    onDrop={(photo) => show({ name: "drop", photo })}
                  />
                  <Facts
                    items={[
                      ...((advert.unit_code ? [[t("Home"), advert.unit_code]] : []) as [
                        string,
                        string,
                      ][]),
                      advert.by_office
                        ? [t("Recommended by"), t("The office")]
                        : [t("From"), advert.mine ? t("You") : advert.author],
                      ...((advert.phone
                        ? [
                            [
                              t("Phone"),
                              <a
                                key="phone"
                                className="link"
                                href={`tel:${advert.phone.replace(/[^\d+]/g, "")}`}
                              >
                                {advert.phone}
                              </a>,
                            ],
                          ]
                        : []) as [string, React.ReactNode][]),
                      [t("Written on"), formatDate(advert.created_at)],
                      ...((advert.status === "open"
                        ? [[t("Can be seen until"), formatDay(dayBefore(advert.ends_on))]]
                        : []) as [string, string][]),
                    ]}
                  />
                  {advert.can.length > 0 && (
                    <div className="flex flex-wrap gap-3">
                      {can("answer") && !advert.talks[0]?.stopped && (
                        <Button variant="primary" onClick={() => show({ name: "answer" })}>
                          {t("Write to {name}", { name: advert.author })}
                        </Button>
                      )}
                      {can("renew") && (
                        <Button variant="primary" onClick={() => show({ name: "renew" })}>
                          {t("Renew")}
                        </Button>
                      )}
                      {can("edit") && (
                        <Button onClick={() => show({ name: "edit" })}>{t("Edit")}</Button>
                      )}
                      {can("end") && (
                        <Button onClick={() => show({ name: "end" })}>{t("End the advert")}</Button>
                      )}
                      {can("report") && (
                        <Button variant="quiet" onClick={() => show({ name: "report" })}>
                          {t("Report it to the office")}
                        </Button>
                      )}
                      {can("block") && (
                        <Button variant="quiet" onClick={() => show({ name: "block" })}>
                          {t("Block {name}", { name: advert.author })}
                        </Button>
                      )}
                    </div>
                  )}
                  {advert.reported && (
                    <p className="text-sm text-muted-foreground">
                      {t("You reported this advert. The office decides about it.")}
                    </p>
                  )}
                  {!advert.mine && !advert.by_office && (
                    <p className="text-sm text-muted-foreground">
                      {t(
                        "The society has not checked this advert. Look at it before you pay, and settle the money between you.",
                      )}
                    </p>
                  )}
                </Panel>
                {(advert.mine || advert.talks.length > 0) && !advert.by_office && (
                  <Section title={advert.mine ? t("Who wrote to you") : t("Your conversation")}>
                    <Panel>
                      {advert.talks.length === 0 && <Empty>{t("Nobody has written yet.")}</Empty>}
                      <ul className="divide-y divide-border">
                        {advert.talks.map((talk) => (
                          <li
                            key={talk.id}
                            className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-3"
                          >
                            <Link href={`/advert-talks/${talk.id}`} className="link">
                              {advert.mine ? talk.with_name : t("Read the messages")}
                            </Link>
                            <span className="text-sm text-muted-foreground">
                              {talk.stopped
                                ? t("Stopped")
                                : t("Last message {when}", { when: formatDateTime(talk.last_at) })}
                            </span>
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                )}
                {advert.reports !== null && (
                  <Section
                    title={t("Reports")}
                    action={
                      <>
                        {can("keep") && (
                          <Button onClick={() => show({ name: "keep" })}>
                            {advert.status === "open" ? t("Nothing is wrong") : t("Show it again")}
                          </Button>
                        )}
                        {can("remove") && (
                          <Button variant="danger" onClick={() => show({ name: "remove" })}>
                            {t("Remove the advert")}
                          </Button>
                        )}
                      </>
                    }
                  >
                    <Panel>
                      {advert.report_list.length === 0 && (
                        <Empty>{t("Nobody has reported this advert.")}</Empty>
                      )}
                      <ul className="divide-y divide-border">
                        {advert.report_list.map((report) => (
                          <li key={`${report.created_at}${report.name}`} className="px-4 py-3">
                            <p className="flex flex-wrap items-center gap-2">
                              <span className="font-medium">{reportReasons[report.reason]}</span>
                              {report.decided && <Badge>{t("Looked at")}</Badge>}
                            </p>
                            {report.words && <Prose>{report.words}</Prose>}
                            <p className="text-sm text-muted-foreground">
                              {report.name}, {report.unit_code}, {formatDateTime(report.created_at)}
                            </p>
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                )}
              </div>

              {open?.name === "edit" && (
                <RulesFirst office={advert.by_office} onClose={close}>
                  <AdvertForm
                    advert={advert}
                    byOffice={advert.by_office}
                    onClose={close}
                    onDone={() => finish(t("The advert was changed."))}
                  />
                </RulesFirst>
              )}
              {open?.name === "photo" && (
                <FileDialog
                  title={t("Add a photo")}
                  save={t("Add a photo")}
                  kind="photo"
                  onClose={close}
                  onSend={async (form) => {
                    await call(
                      api.POST("/adverts/{advertId}/photos", {
                        ...path,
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
                  title={t("Remove this photo?")}
                  confirm={t("Remove")}
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.DELETE("/advert-photos/{advertPhotoId}", {
                        params: { path: { advertPhotoId: open.photo } },
                      }),
                    );
                    await finish(t("The photo was removed."));
                  }}
                >
                  <p>{t("Nobody sees it any more.")}</p>
                </ActionDialog>
              )}
              {open?.name === "end" && (
                <ActionDialog
                  title={t("End the advert?")}
                  confirm={t("End the advert")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/adverts/{advertId}/end", path));
                    await finish(t("The advert has ended. Nobody sees it any more."));
                  }}
                >
                  <p>
                    {t(
                      "This is for something that is sold or no longer offered. It cannot come back.",
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "renew" && (
                <ActionDialog
                  title={t("Renew the advert?")}
                  confirm={t("Renew")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/adverts/{advertId}/renew", path));
                    await finish(t("The advert was renewed."));
                  }}
                >
                  <p>
                    {advert.by_office
                      ? t("It can be seen for one more year.")
                      : t("It can be seen for 30 more days.")}
                  </p>
                  {advert.status === "over" && !advert.by_office && (
                    <p>
                      {t(
                        "We deleted your phone number when the time was over. Edit the advert afterwards if neighbours should see it.",
                      )}
                    </p>
                  )}
                </ActionDialog>
              )}
              {open?.name === "answer" && (
                <RulesFirst onClose={close}>
                  <FormDialog
                    title={t("Write to {name}", { name: advert.author })}
                    schema={messageForm}
                    defaults={{ words: "" }}
                    save={t("Send")}
                    onClose={close}
                    onSave={async (body) => {
                      const { data } = await call(
                        api.POST("/adverts/{advertId}/messages", { ...path, body }),
                      );
                      router.push(`/advert-talks/${data.id}`);
                    }}
                  >
                    {(form) => (
                      <TextArea
                        form={form}
                        name="words"
                        label={t("Your message")}
                        hint={t("Only the two of you can read it.")}
                        rows={4}
                      />
                    )}
                  </FormDialog>
                </RulesFirst>
              )}
              {open?.name === "report" && (
                <ReportDialog
                  onClose={close}
                  onSave={async (body) => {
                    await call(api.POST("/adverts/{advertId}/report", { ...path, body }));
                    // The third home hides it, and then this page has nothing left to show.
                    router.replace(list(advert));
                  }}
                >
                  <p>{t("The office sees that it was you. The author does not.")}</p>
                </ReportDialog>
              )}
              {open?.name === "block" && (
                <BlockDialog
                  name={advert.author}
                  of={{ advert_id: advert.id }}
                  onClose={close}
                  onDone={() => router.replace(list(advert))}
                />
              )}
              {open?.name === "remove" && (
                <ReasonDialog
                  title={t("Remove the advert?")}
                  confirm={t("Remove the advert")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/adverts/{advertId}/remove", { ...path, body: { reason } }),
                    );
                    await finish(t("The advert was removed."));
                  }}
                >
                  <p>{t("Nobody sees it any more. The author reads your reason.")}</p>
                </ReasonDialog>
              )}
              {open?.name === "keep" && (
                <ActionDialog
                  title={advert.status === "open" ? t("Is nothing wrong?") : t("Show it again?")}
                  confirm={advert.status === "open" ? t("Nothing is wrong") : t("Show it again")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/adverts/{advertId}/keep", path));
                    await finish(t("The advert can be seen, and the reports are settled."));
                  }}
                >
                  <p>
                    {t(
                      "It is shown for a week at least. The reports so far no longer count, and only three other homes can hide it again.",
                    )}
                  </p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

export const messageForm = z.object({ words: text(1000) });

/** The API names the first day on which nobody sees it. */
function dayBefore(day: string): string {
  const date = new Date(`${day}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() - 1);
  return date.toISOString().slice(0, 10);
}

function AdvertPhotos({
  advert,
  onAdd,
  onDrop,
}: {
  advert: Advert;
  onAdd: () => void;
  onDrop: (photo: string) => void;
}) {
  const [large, setLarge] = useState<number>();
  const edits = advert.can.includes("edit");
  const name = (index: number) => t("Photo {nth}", { nth: index + 1 });
  if (!edits && advert.photos.length === 0) return null;
  return (
    <div className="space-y-3">
      {advert.photos.length > 0 && (
        <ul className="flex flex-wrap gap-3">
          {advert.photos.map((photo, index) => (
            <li key={photo}>
              <button
                type="button"
                className="block overflow-hidden rounded-md border border-border hover:border-foreground"
                onClick={() => setLarge(index)}
              >
                <Picture
                  id={[photo]}
                  alt={name(index)}
                  read={readPhoto(photo)}
                  className="size-28 sm:size-40"
                />
              </button>
              {edits && (
                <Button variant="quiet" onClick={() => onDrop(photo)}>
                  {t("Remove")}
                  <span className="sr-only"> {name(index)}</span>
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {edits && advert.photos.length < maxPhotos && (
        <Button onClick={onAdd}>{t("Add a photo")}</Button>
      )}
      {large !== undefined && advert.photos[large] && (
        <Dialog title={name(large)} light onClose={() => setLarge(undefined)}>
          <Picture
            id={[advert.photos[large], "large"]}
            alt={name(large)}
            read={readPhoto(advert.photos[large])}
            className="min-h-40 max-h-[70dvh] w-full object-contain"
          />
          <div className="mt-6 flex justify-end">
            <Button onClick={() => setLarge(undefined)}>{t("Close")}</Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}
