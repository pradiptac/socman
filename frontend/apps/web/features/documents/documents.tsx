"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { Controller } from "react-hook-form";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
  type Form,
} from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { UnitPicker, type PickedUnit } from "@/features/finance/unit-picker";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type DocumentListItem, type SharedDocument } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDate, formatDateTime, formatSize } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { DocumentTabs } from "./frame";
import { audiences, categories, readersOf } from "./words";

const details = z
  .object({
    title: text(200),
    category: z.enum(codesOf(categories)),
    description: optionalText(1000),
    audience: z.enum(codesOf(audiences)),
    unit: z.custom<PickedUnit | null>(),
    sensitive: z.boolean(),
  })
  .refine((values) => values.audience !== "unit" || values.unit, {
    path: ["unit"],
    error: () => t("Choose a unit."),
  })
  .transform(({ unit, ...values }) => ({
    ...values,
    unit_id: values.audience === "unit" ? (unit?.id ?? null) : null,
  }));

function Fields({ form }: { form: Form<z.input<typeof details>> }) {
  return (
    <>
      <Input form={form} name="title" label={t("Title")} />
      <Select form={form} name="category" label={t("Kind")} options={choices(categories)} />
      <TextArea form={form} name="description" label={t("What it is about (optional)")} rows={3} />
      <Select
        form={form}
        name="audience"
        label={t("Who can open it")}
        options={choices(audiences)}
      />
      {form.watch("audience") === "unit" && (
        <div className="space-y-2">
          <Controller
            control={form.control}
            name="unit"
            render={({ field, fieldState }) => (
              <UnitPicker
                value={field.value}
                error={fieldState.error?.message}
                onChange={field.onChange}
              />
            )}
          />
          <p className="text-sm text-muted-foreground">
            {t(
              "The office and those who own or live in this unit today can open it. Whoever comes later does not see it.",
            )}
          </p>
        </div>
      )}
      <label className="flex gap-3">
        <input
          type="checkbox"
          className="mt-1 size-4 shrink-0 accent-primary"
          {...form.register("sensitive")}
        />
        <span>
          <span className="block font-medium">{t("Record who opens it")}</span>
          <span className="block text-sm text-muted-foreground">
            {t("For sensitive documents. The office then sees who opened it and when.")}
          </span>
        </span>
      </label>
    </>
  );
}

const upload = (documentId: string, form: FormData) =>
  call(
    api.POST("/documents/{documentId}/versions", {
      params: { path: { documentId } },
      body: { file: "" }, // The form is what is sent.
      bodySerializer: () => form,
    }),
  );

function FileState({ file }: { file: DocumentListItem["file"] }) {
  if (!file) return <Badge attention>{t("No file yet")}</Badge>;
  if (file.scan === "waiting") return <Badge>{t("Being checked for viruses")}</Badge>;
  if (file.scan === "infected") return <Badge attention>{t("Holds a virus")}</Badge>;
  return null;
}

export function Documents() {
  const { me, may, can, societyId } = useCurrent();
  const openNew = useOpenNew();
  const [typed, setTyped] = useState("");
  const [category, setCategory] = useState("");
  const [withdrawn, setWithdrawn] = useState(false);
  const [adding, setAdding] = useState<"details" | { id: string; title: string }>();
  const search = useDeferredValue(typed.trim());
  const documents = usePages(["documents", societyId, search, category, withdrawn], (cursor) =>
    call(
      api.GET("/societies/{societyId}/documents", {
        params: {
          path: { societyId },
          query: {
            cursor,
            search: search || undefined,
            category: (category || undefined) as DocumentListItem["category"] | undefined,
            withdrawn: withdrawn || undefined,
          },
        },
      }),
    ),
  );
  return (
    <>
      <DocumentTabs />
      <PageHeader
        title={t("Documents")}
        intro={t("What {society_name} shares with you.", { society_name: me.context.society_name })}
        action={
          may("documents.document.manage") && (
            <Button variant="primary" onClick={() => setAdding("details")}>
              <Plus aria-hidden />
              {t("Add a document")}
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-x-4 gap-y-3">
        <input
          type="search"
          aria-label={t("Search documents")}
          placeholder={t("Search by title or text")}
          className="control max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <select
          aria-label={t("Kind")}
          className="control w-auto"
          value={category}
          onChange={(event) => setCategory(event.target.value)}
        >
          <option value="">{t("Every kind")}</option>
          {choices(categories).map(([value, words]) => (
            <option key={value} value={value}>
              {words}
            </option>
          ))}
        </select>
        {can("documents.document.manage") && (
          <label className="flex min-h-11 items-center gap-2">
            <input
              type="checkbox"
              className="size-5 accent-primary"
              checked={withdrawn}
              onChange={(event) => setWithdrawn(event.target.checked)}
            />
            {t("Withdrawn ones")}
          </label>
        )}
      </div>
      <Loaded query={documents}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search || category
                  ? t("No document matches this search.")
                  : withdrawn
                    ? t("Nothing was withdrawn.")
                    : t("There are no documents yet.")}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Title")}</th>
                    <th scope="col">{t("Kind")}</th>
                    {can("documents.document.manage") && <th scope="col">{t("For")}</th>}
                    <th scope="col">{t("Changed")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((document) => (
                    <tr key={document.id}>
                      <td>
                        <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
                          <Link href={`/documents/${document.id}`} className="link">
                            {document.title}
                          </Link>
                          <FileState file={document.file} />
                          {document.unit_code && !can("documents.document.manage") && (
                            <Badge>{t("For {unit_code}", { unit_code: document.unit_code })}</Badge>
                          )}
                        </span>
                      </td>
                      <td data-label={t("Kind")}>{categories[document.category]}</td>
                      {can("documents.document.manage") && (
                        <td data-label={t("For")}>{readersOf(document)}</td>
                      )}
                      <td data-label={t("Changed")} className="whitespace-nowrap">
                        {formatDate(document.updated_at)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={documents} words={t("Show more documents")} />
          </Panel>
        )}
      </Loaded>
      {adding === "details" && (
        <FormDialog
          title={t("Add a document")}
          schema={details}
          defaults={{
            title: "",
            category: "rules",
            description: "",
            audience: "everyone",
            unit: null,
            sensitive: false,
          }}
          save={t("Continue to the file")}
          onClose={() => setAdding(undefined)}
          onSave={async (body, key) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/documents", {
                params: { path: { societyId }, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            setAdding({ id: data.id, title: body.title });
          }}
        >
          {(form) => <Fields form={form} />}
        </FormDialog>
      )}
      {typeof adding === "object" && (
        <FileDialog
          title={t("Choose the file of {title}", { title: adding.title })}
          save={t("Add the file")}
          onSend={async (form) => {
            await upload(adding.id, form);
            openNew(`/documents/${adding.id}`);
          }}
          // The document is there already, so the file can also follow later.
          onClose={() => openNew(`/documents/${adding.id}`)}
        />
      )}
    </>
  );
}

const lowerFirst = (words: string) => words.charAt(0).toLowerCase() + words.slice(1);

const readFile = (documentId: string, version?: number) =>
  call(
    api.GET("/documents/{documentId}/download-url", {
      params: { path: { documentId }, query: { version } },
    }),
  );

export function DocumentDetails({ id }: { id: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "file" | "withdraw" | "restore";
    document: SharedDocument;
  }>();
  const params = { path: { documentId: id } };
  const query = useQuery({
    queryKey: ["document", id],
    queryFn: async () => (await call(api.GET("/documents/{documentId}", { params }))).data,
    // The check takes a few seconds, and then the file opens.
    refetchInterval: ({ state }) => (state.data?.file?.scan === "waiting" ? 3000 : false),
  });
  const mayManage = may("documents.document.manage");
  return (
    <Loaded query={query}>
      {(document) => {
        const { file, versions, readers } = document;
        const live = document.status === "current";
        const opens = file && (file.scan === "clean" || file.scan === "not_needed");
        return (
          <>
            <PageHeader
              title={document.title}
              intro={categories[document.category]}
              action={
                mayManage && (
                  <div className="flex flex-wrap gap-3">
                    {live ? (
                      <>
                        <Button onClick={() => show({ name: "withdraw", document })}>
                          {t("Withdraw")}
                        </Button>
                        <Button onClick={() => show({ name: "edit", document })}>
                          {t("Edit")}
                        </Button>
                        <Button
                          variant={file ? "secondary" : "primary"}
                          onClick={() => show({ name: "file", document })}
                        >
                          {file ? t("Add a new version") : t("Add the file")}
                        </Button>
                      </>
                    ) : (
                      <Button onClick={() => show({ name: "restore", document })}>
                        {t("Bring it back")}
                      </Button>
                    )}
                  </div>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-8">
              {!live && (
                <Notice tone="warning">
                  {t("This document was withdrawn: {withdrawn_reason}", {
                    withdrawn_reason: document.withdrawn_reason,
                  })}
                </Notice>
              )}
              {!file && (
                <Notice tone="warning">
                  {t("It has no file yet. Others see it as soon as you add one.")}
                </Notice>
              )}
              {file?.scan === "waiting" && (
                <Notice>{t("The file is being checked for viruses. It opens in a moment.")}</Notice>
              )}
              {file?.scan === "infected" && (
                <Notice tone="error">
                  {t("This file holds a virus, so nobody can open it.{mayManage}", {
                    mayManage: mayManage && " " + t("Add a clean version."),
                  })}
                </Notice>
              )}
              <Panel className="space-y-4 p-6">
                {document.description && <Prose>{document.description}</Prose>}
                {file && (
                  <div className="flex flex-wrap items-center gap-x-6">
                    <p>
                      <span className="font-medium break-all">{file.file_name}</span>{" "}
                      <span className="text-muted-foreground">{formatSize(file.size_bytes)}</span>
                    </p>
                    {opens && (
                      <OpenFile
                        words={t("Download")}
                        about={document.title}
                        read={() => readFile(document.id)}
                      />
                    )}
                  </div>
                )}
                {document.sensitive && (
                  <p className="text-sm text-muted-foreground">
                    {t("The office sees who opened this document, and when.")}
                  </p>
                )}
                <Facts
                  items={[
                    [t("Who can open it"), readersOf(document)],
                    [t("Changed on"), formatDate(document.updated_at)],
                  ]}
                />
              </Panel>
              {versions && versions.length > 1 && (
                <Section title={t("Versions")}>
                  <Panel>
                    <ul className="divide-y divide-border">
                      {versions.map((version) => (
                        <li
                          key={version.number}
                          className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                        >
                          <p>
                            <span className="font-medium">
                              {t("Version {number}", { number: version.number })}
                            </span>{" "}
                            {version.number === file?.number && (
                              <Badge>{t("Shown to readers")}</Badge>
                            )}
                            <span className="block text-sm text-muted-foreground">
                              {t("Added by {added_by} on {added_at}", {
                                added_by: version.added_by,
                                added_at: formatDate(version.added_at),
                              })}
                            </span>
                          </p>
                          <span className="flex items-center gap-3">
                            <FileState file={version} />
                            {version.scan !== "waiting" && version.scan !== "infected" && (
                              <OpenFile
                                words={t("Download")}
                                about={t("version {number}", { number: version.number })}
                                read={() => readFile(document.id, version.number)}
                              />
                            )}
                          </span>
                        </li>
                      ))}
                    </ul>
                  </Panel>
                </Section>
              )}
              {document.sensitive && readers && (
                <Section title={t("Who opened it")}>
                  <Panel>
                    {readers.length === 0 ? (
                      <Empty>{t("Nobody yet.")}</Empty>
                    ) : (
                      <ul className="divide-y divide-border">
                        {readers.map((reader, i) => (
                          <li key={i} className="flex flex-wrap gap-x-4 px-4 py-2">
                            <span className="font-medium">{reader.name}</span>
                            <span className="text-muted-foreground">
                              {t("{opened_at}, version {number}", {
                                opened_at: formatDateTime(reader.opened_at),
                                number: reader.number,
                              })}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </Panel>
                </Section>
              )}
            </div>
            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit document")}
                schema={details}
                defaults={{
                  title: open.document.title,
                  category: open.document.category,
                  description: open.document.description ?? "",
                  audience: open.document.audience,
                  unit: open.document.unit_id
                    ? { id: open.document.unit_id, code: open.document.unit_code ?? "" }
                    : null,
                  sensitive: open.document.sensitive,
                }}
                save={t("Save changes")}
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/documents/{documentId}", {
                      params,
                      body: { ...values, version: open.document.version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => <Fields form={form} />}
              </FormDialog>
            )}
            {open?.name === "file" && (
              <FileDialog
                title={open.document.file ? t("Add a new version") : t("Add the file")}
                save={t("Add the file")}
                onClose={close}
                onSend={async (form) => {
                  await upload(document.id, form);
                  await finish(t("The file was added."));
                }}
              />
            )}
            {open?.name === "withdraw" && (
              <ReasonDialog
                title={t("Withdraw this document?")}
                confirm={t("Withdraw")}
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/documents/{documentId}/withdraw", { params, body: { reason } }),
                  );
                  await finish(t("The document was withdrawn."));
                }}
              >
                <p>{t("Readers no longer see it. The office keeps it, with your reason.")}</p>
              </ReasonDialog>
            )}
            {open?.name === "restore" && (
              <ActionDialog
                title={t("Bring this document back?")}
                confirm={t("Bring it back")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/documents/{documentId}/restore", { params }));
                  await finish(t("The document is back."));
                }}
              >
                <p>
                  {t("These can open it again: {value}.", {
                    value: lowerFirst(readersOf(open.document)),
                  })}
                </p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
