"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { Done, FormDialog, Input, ReasonDialog } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { api, call, type Asset, type AssetDocument } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate, formatDateTime, formatDay } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { ContractList } from "./contracts";
import { AssetForm } from "./equipment";
import { NewTicket } from "./new-ticket";
import { PlanList } from "./plans";
import { MaintenanceTabs } from "./tabs";
import { TicketList } from "./tickets";
import { count } from "./words";

type Open = { name: "edit" | "retire" | "read" | "attach" | "report" };

export function AssetDetails({ id }: { id: string }) {
  const { may } = useCurrent();
  const path = { params: { path: { assetId: id } } };
  const query = useQuery({
    queryKey: ["asset", id],
    queryFn: async () => (await call(api.GET("/assets/{assetId}", path))).data,
  });
  const history = usePages(["asset-tickets", id], (cursor) =>
    call(
      api.GET("/assets/{assetId}/tickets", {
        params: { path: { assetId: id }, query: { cursor } },
      }),
    ),
  );
  const { open, done, show, close, finish } = useDialogs<Open>();
  const manages = may("maintenance.asset.manage");
  return (
    <>
      <MaintenanceTabs />
      <Loaded query={query}>
        {(asset) => {
          const inUse = asset.status === "active";
          return (
            <>
              <PageHeader
                title={asset.name}
                intro={[asset.code, asset.category_name, asset.place].filter(Boolean).join(", ")}
                action={
                  <div className="flex flex-wrap gap-3">
                    {inUse && may("maintenance.ticket.create") && (
                      <Button variant="primary" onClick={() => show({ name: "report" })}>
                        {t("Report a problem")}
                      </Button>
                    )}
                    {inUse && manages && (
                      <>
                        <Button onClick={() => show({ name: "edit" })}>{t("Edit")}</Button>
                        <Button onClick={() => show({ name: "retire" })}>
                          {t("Take out of use")}
                        </Button>
                      </>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {!inUse && asset.retired_at && (
                  <Notice tone="warning">
                    {t("Out of use since {retired_at}: {retired_reason}", {
                      retired_at: formatDate(asset.retired_at),
                      retired_reason: asset.retired_reason,
                    })}
                  </Notice>
                )}
                <About asset={asset} />
                <Section
                  title={t("Readings")}
                  action={
                    inUse &&
                    may("maintenance.reading.record") && (
                      <Button onClick={() => show({ name: "read" })}>
                        <Plus aria-hidden />
                        {t("Add a reading")}
                      </Button>
                    )
                  }
                >
                  <Panel>
                    {asset.readings.length === 0 ? (
                      <Empty>
                        {t("Nothing has been read yet, such as running hours or a pressure.")}
                      </Empty>
                    ) : (
                      <table className="table">
                        <thead>
                          <tr>
                            <th scope="col">{t("What")}</th>
                            <th scope="col">{t("Value")}</th>
                            <th scope="col">{t("Read")}</th>
                          </tr>
                        </thead>
                        <tbody>
                          {asset.readings.map((reading) => (
                            <tr key={reading.id}>
                              <td className="font-medium">{reading.name}</td>
                              <td data-label={t("Value")}>{count(reading.value)}</td>
                              <td data-label={t("Read")}>
                                {formatDateTime(reading.read_at)}
                                {reading.read_by &&
                                  t(" by {read_by}", { read_by: reading.read_by })}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    )}
                  </Panel>
                </Section>
                <Section title={t("Work on it")}>
                  <Loaded query={history}>
                    {(rows) => (
                      <Panel>
                        {rows.length === 0 ? (
                          <Empty>{t("No work has been recorded for it that you can see.")}</Empty>
                        ) : (
                          <TicketList rows={rows} what="person" />
                        )}
                        <LoadMore query={history} />
                      </Panel>
                    )}
                  </Loaded>
                </Section>
                {asset.plans.length > 0 && (
                  <Section title={t("Regular work")}>
                    <Panel>
                      <PlanList rows={asset.plans} />
                    </Panel>
                  </Section>
                )}
                {asset.contracts.length > 0 && (
                  <Section title={t("Contracts and warranties")}>
                    <Panel>
                      <ContractList rows={asset.contracts} />
                    </Panel>
                  </Section>
                )}
                {(asset.documents.length > 0 || manages) && (
                  <Section
                    title={t("Documents")}
                    action={
                      manages && (
                        <Button onClick={() => show({ name: "attach" })}>
                          <Plus aria-hidden />
                          {t("Add a document")}
                        </Button>
                      )
                    }
                  >
                    <Panel>
                      {asset.documents.length === 0 ? (
                        <Empty>
                          {t("Add the manual or the invoice, so that everyone finds it here.")}
                        </Empty>
                      ) : (
                        <ul className="divide-y divide-border">
                          {asset.documents.map((file) => (
                            <Document key={file.id} file={file} />
                          ))}
                        </ul>
                      )}
                    </Panel>
                  </Section>
                )}
              </div>
              {open?.name === "report" && <NewTicket asset={asset} onClose={close} />}
              {open?.name === "edit" && (
                <AssetForm
                  asset={asset}
                  onClose={close}
                  onDone={() => finish(t("The changes were saved."))}
                />
              )}
              {open?.name === "retire" && (
                <ReasonDialog
                  title={t("Take {name} out of use?", { name: asset.name })}
                  confirm={t("Take out of use")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(api.POST("/assets/{assetId}/retire", { ...path, body: { reason } }));
                    await finish(t("{name} is out of use.", { name: asset.name }));
                  }}
                >
                  <p>
                    {t("This cannot be undone. Its history stays, and regular work on it stops.")}
                  </p>
                </ReasonDialog>
              )}
              {open?.name === "read" && (
                <AddReading asset={asset} onClose={close} onDone={finish} />
              )}
              {open?.name === "attach" && (
                <AddDocument asset={asset} onClose={close} onDone={finish} />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function About({ asset }: { asset: Asset }) {
  const facts = [
    [t("Maker"), asset.manufacturer],
    [t("Model"), asset.model],
    [t("Serial number"), asset.serial_number],
    [t("In use since"), asset.installed_on && formatDay(asset.installed_on)],
  ].filter((fact): fact is [string, string] => !!fact[1]);
  if (facts.length === 0) return null;
  return (
    <Panel className="p-6">
      <Facts items={facts} />
    </Panel>
  );
}

const reading = z.object({
  name: text(60),
  value: z
    .string()
    .trim()
    .regex(/^-?\d{1,12}(\.\d{1,3})?$/, say("Enter a number, such as 4391.5."))
    .transform(Number),
});

type Saved = { asset: Asset; onClose: () => void; onDone: (message: string) => Promise<unknown> };

function AddReading({ asset, onClose, onDone }: Saved) {
  const known = [...new Set(asset.readings.map((entry) => entry.name))];
  return (
    <FormDialog
      title={t("Add a reading")}
      schema={reading}
      defaults={{ name: known[0] ?? "", value: "" }}
      save={t("Add reading")}
      onClose={onClose}
      onSave={async (body, key) => {
        await call(
          api.POST("/assets/{assetId}/readings", {
            params: { path: { assetId: asset.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await onDone(t("The reading was added."));
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label={t("What you read")}
            hint={t("Such as Running hours.")}
          />
          <Input form={form} name="value" inputMode="decimal" label={t("Value")} />
        </>
      )}
    </FormDialog>
  );
}

function Document({ file }: { file: AssetDocument }) {
  const params = { path: { assetDocumentId: file.id } };
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2">
      <span>
        <span className="font-medium break-all">{file.file_name}</span>
        <span className="text-sm text-muted-foreground">, {formatDate(file.created_at)}</span>
      </span>
      <OpenFile
        words={t("Download")}
        about={file.file_name}
        read={() => call(api.GET("/asset-documents/{assetDocumentId}", { params }))}
      />
    </li>
  );
}

function AddDocument({ asset, onClose, onDone }: Saved) {
  return (
    <FileDialog
      title={t("Add a document about {name}", { name: asset.name })}
      save={t("Add document")}
      onClose={onClose}
      onSend={async (form) => {
        await call(
          api.POST("/assets/{assetId}/documents", {
            params: { path: { assetId: asset.id } },
            body: { file: "" }, // The type describes a file as text. The form is what is sent.
            bodySerializer: () => form,
          }),
        );
        await onDone(t("The document was added."));
      }}
    />
  );
}
