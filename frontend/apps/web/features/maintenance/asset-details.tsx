"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog } from "@/components/forms";
import {
  Button,
  Dialog,
  DialogActions,
  Empty,
  Facts,
  Field,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { api, call, errorMessage, type Asset, type AssetDocument } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate, formatDateTime, formatDay } from "@/lib/format";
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
                        Report a problem
                      </Button>
                    )}
                    {inUse && manages && (
                      <>
                        <Button onClick={() => show({ name: "edit" })}>Edit</Button>
                        <Button onClick={() => show({ name: "retire" })}>Take out of use</Button>
                      </>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {!inUse && asset.retired_at && (
                  <Notice tone="warning">
                    Out of use since {formatDate(asset.retired_at)}: {asset.retired_reason}
                  </Notice>
                )}
                <About asset={asset} />
                <Section
                  title="Readings"
                  action={
                    inUse &&
                    may("maintenance.reading.record") && (
                      <Button onClick={() => show({ name: "read" })}>Add a reading</Button>
                    )
                  }
                >
                  <Panel>
                    {asset.readings.length === 0 ? (
                      <Empty>Nothing has been read yet, such as running hours or a pressure.</Empty>
                    ) : (
                      <table className="table">
                        <thead>
                          <tr>
                            <th scope="col">What</th>
                            <th scope="col">Value</th>
                            <th scope="col">Read</th>
                          </tr>
                        </thead>
                        <tbody>
                          {asset.readings.map((reading) => (
                            <tr key={reading.id}>
                              <td className="font-medium">{reading.name}</td>
                              <td data-label="Value">{count(reading.value)}</td>
                              <td data-label="Read">
                                {formatDateTime(reading.read_at)}
                                {reading.read_by && ` by ${reading.read_by}`}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    )}
                  </Panel>
                </Section>
                <Section title="Work on it">
                  <Loaded query={history}>
                    {(rows) => (
                      <Panel>
                        {rows.length === 0 ? (
                          <Empty>No work has been recorded for it that you can see.</Empty>
                        ) : (
                          <TicketList rows={rows} what="person" />
                        )}
                        <LoadMore query={history} />
                      </Panel>
                    )}
                  </Loaded>
                </Section>
                {asset.plans.length > 0 && (
                  <Section title="Regular work">
                    <Panel>
                      <PlanList rows={asset.plans} />
                    </Panel>
                  </Section>
                )}
                {asset.contracts.length > 0 && (
                  <Section title="Contracts and warranties">
                    <Panel>
                      <ContractList rows={asset.contracts} />
                    </Panel>
                  </Section>
                )}
                {(asset.documents.length > 0 || manages) && (
                  <Section
                    title="Documents"
                    action={
                      manages && (
                        <Button onClick={() => show({ name: "attach" })}>Add a document</Button>
                      )
                    }
                  >
                    <Panel>
                      {asset.documents.length === 0 ? (
                        <Empty>
                          Add the manual or the invoice, so that everyone finds it here.
                        </Empty>
                      ) : (
                        <ul className="divide-y divide-line">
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
                  onDone={() => finish("The changes were saved.")}
                />
              )}
              {open?.name === "retire" && (
                <ReasonDialog
                  title={`Take ${asset.name} out of use?`}
                  confirm="Take out of use"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(api.POST("/assets/{assetId}/retire", { ...path, body: { reason } }));
                    await finish(`${asset.name} is out of use.`);
                  }}
                >
                  <p>This cannot be undone. Its history stays, and regular work on it stops.</p>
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
    ["Maker", asset.manufacturer],
    ["Model", asset.model],
    ["Serial number", asset.serial_number],
    ["In use since", asset.installed_on && formatDay(asset.installed_on)],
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
    .regex(/^-?\d{1,12}(\.\d{1,3})?$/, "Enter a number, such as 4391.5.")
    .transform(Number),
});

type Saved = { asset: Asset; onClose: () => void; onDone: (message: string) => Promise<unknown> };

function AddReading({ asset, onClose, onDone }: Saved) {
  const known = [...new Set(asset.readings.map((entry) => entry.name))];
  return (
    <FormDialog
      title="Add a reading"
      schema={reading}
      defaults={{ name: known[0] ?? "", value: "" }}
      save="Add reading"
      onClose={onClose}
      onSave={async (body, key) => {
        await call(
          api.POST("/assets/{assetId}/readings", {
            params: { path: { assetId: asset.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await onDone("The reading was added.");
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label="What you read" hint="Such as Running hours." />
          <Input form={form} name="value" inputMode="decimal" label="Value" />
        </>
      )}
    </FormDialog>
  );
}

function Document({ file }: { file: AssetDocument }) {
  const open = useMutation({
    mutationFn: async () =>
      (
        await call(
          api.GET("/asset-documents/{assetDocumentId}", {
            params: { path: { assetDocumentId: file.id } },
          }),
        )
      ).data,
    onSuccess: ({ url }) => window.location.assign(url),
  });
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2">
      <span>
        <span className="font-medium break-all">{file.file_name}</span>
        <span className="text-sm text-muted">, {formatDate(file.created_at)}</span>
      </span>
      <Button variant="quiet" busy={open.isPending} onClick={() => open.mutate()}>
        Download<span className="sr-only"> {file.file_name}</span>
      </Button>
      {open.error && <FormError message={errorMessage(open.error)} />}
    </li>
  );
}

const accepted = ["application/pdf", "image/jpeg", "image/png"];

function AddDocument({ asset, onClose, onDone }: Saved) {
  const [file, setFile] = useState<File>();
  const [problem, setProblem] = useState<string>();
  const upload = useMutation({
    mutationFn: async (chosenFile: File) => {
      const form = new FormData();
      form.append("file", chosenFile);
      await call(
        api.POST("/assets/{assetId}/documents", {
          params: { path: { assetId: asset.id } },
          body: { file: "" }, // The type describes a file as text. The form below is what is sent.
          bodySerializer: () => form,
        }),
      );
      await onDone("The document was added.");
    },
  });
  return (
    <Dialog title={`Add a document about ${asset.name}`} onClose={onClose}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!file) setProblem("Choose a file.");
          else if (!accepted.includes(file.type)) setProblem("Choose a PDF, JPEG or PNG file.");
          else if (file.size > 10 * 1024 * 1024) setProblem("Choose a file of at most 10 MB.");
          else upload.mutate(file);
        }}
      >
        <FormError message={upload.error ? errorMessage(upload.error) : undefined} />
        <Field label="File" hint="PDF, JPEG or PNG, up to 10 MB." error={problem}>
          {(props) => (
            <input
              type="file"
              accept={accepted.join(",")}
              {...props}
              onChange={(event) => {
                setProblem(undefined);
                setFile(event.target.files?.[0]);
              }}
            />
          )}
        </Field>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={upload.isPending}>
            Add document
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
