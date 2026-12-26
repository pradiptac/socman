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
    message: "Choose a unit.",
  })
  .transform(({ unit, ...values }) => ({
    ...values,
    unit_id: values.audience === "unit" ? (unit?.id ?? null) : null,
  }));

function Fields({ form }: { form: Form<z.input<typeof details>> }) {
  return (
    <>
      <Input form={form} name="title" label="Title" />
      <Select form={form} name="category" label="Kind" options={choices(categories)} />
      <TextArea form={form} name="description" label="What it is about (optional)" rows={3} />
      <Select form={form} name="audience" label="Who can open it" options={choices(audiences)} />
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
            The office and those who own or live in this unit today can open it. Whoever comes later
            does not see it.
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
          <span className="block font-medium">Record who opens it</span>
          <span className="block text-sm text-muted-foreground">
            For sensitive documents. The office then sees who opened it and when.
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
  if (!file) return <Badge attention>No file yet</Badge>;
  if (file.scan === "waiting") return <Badge>Being checked for viruses</Badge>;
  if (file.scan === "infected") return <Badge attention>Holds a virus</Badge>;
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
        title="Documents"
        intro={`What ${me.context.society_name} shares with you.`}
        action={
          may("documents.document.manage") && (
            <Button variant="primary" onClick={() => setAdding("details")}>
              <Plus aria-hidden />
              Add a document
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-x-4 gap-y-3">
        <input
          type="search"
          aria-label="Search documents"
          placeholder="Search by title or text"
          className="control max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <select
          aria-label="Kind"
          className="control w-auto"
          value={category}
          onChange={(event) => setCategory(event.target.value)}
        >
          <option value="">Every kind</option>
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
            Withdrawn ones
          </label>
        )}
      </div>
      <Loaded query={documents}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search || category
                  ? "No document matches this search."
                  : withdrawn
                    ? "Nothing was withdrawn."
                    : "There are no documents yet."}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Title</th>
                    <th scope="col">Kind</th>
                    {can("documents.document.manage") && <th scope="col">For</th>}
                    <th scope="col">Changed</th>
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
                            <Badge>For {document.unit_code}</Badge>
                          )}
                        </span>
                      </td>
                      <td data-label="Kind">{categories[document.category]}</td>
                      {can("documents.document.manage") && (
                        <td data-label="For">{readersOf(document)}</td>
                      )}
                      <td data-label="Changed" className="whitespace-nowrap">
                        {formatDate(document.updated_at)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={documents} words="Show more documents" />
          </Panel>
        )}
      </Loaded>
      {adding === "details" && (
        <FormDialog
          title="Add a document"
          schema={details}
          defaults={{
            title: "",
            category: "rules",
            description: "",
            audience: "everyone",
            unit: null,
            sensitive: false,
          }}
          save="Continue to the file"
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
          title={`Choose the file of ${adding.title}`}
          save="Add the file"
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
                          Withdraw
                        </Button>
                        <Button onClick={() => show({ name: "edit", document })}>Edit</Button>
                        <Button
                          variant={file ? "secondary" : "primary"}
                          onClick={() => show({ name: "file", document })}
                        >
                          {file ? "Add a new version" : "Add the file"}
                        </Button>
                      </>
                    ) : (
                      <Button onClick={() => show({ name: "restore", document })}>
                        Bring it back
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
                  This document was withdrawn: {document.withdrawn_reason}
                </Notice>
              )}
              {!file && (
                <Notice tone="warning">
                  It has no file yet. Others see it as soon as you add one.
                </Notice>
              )}
              {file?.scan === "waiting" && (
                <Notice>The file is being checked for viruses. It opens in a moment.</Notice>
              )}
              {file?.scan === "infected" && (
                <Notice tone="error">
                  This file holds a virus, so nobody can open it.
                  {mayManage && " Add a clean version."}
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
                        words="Download"
                        about={document.title}
                        read={() => readFile(document.id)}
                      />
                    )}
                  </div>
                )}
                {document.sensitive && (
                  <p className="text-sm text-muted-foreground">
                    The office sees who opened this document, and when.
                  </p>
                )}
                <Facts
                  items={[
                    ["Who can open it", readersOf(document)],
                    ["Changed on", formatDate(document.updated_at)],
                  ]}
                />
              </Panel>
              {versions && versions.length > 1 && (
                <Section title="Versions">
                  <Panel>
                    <ul className="divide-y divide-border">
                      {versions.map((version) => (
                        <li
                          key={version.number}
                          className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                        >
                          <p>
                            <span className="font-medium">Version {version.number}</span>{" "}
                            {version.number === file?.number && <Badge>Shown to readers</Badge>}
                            <span className="block text-sm text-muted-foreground">
                              Added by {version.added_by} on {formatDate(version.added_at)}
                            </span>
                          </p>
                          <span className="flex items-center gap-3">
                            <FileState file={version} />
                            {version.scan !== "waiting" && version.scan !== "infected" && (
                              <OpenFile
                                words="Download"
                                about={`version ${version.number}`}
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
                <Section title="Who opened it">
                  <Panel>
                    {readers.length === 0 ? (
                      <Empty>Nobody yet.</Empty>
                    ) : (
                      <ul className="divide-y divide-border">
                        {readers.map((reader, i) => (
                          <li key={i} className="flex flex-wrap gap-x-4 px-4 py-2">
                            <span className="font-medium">{reader.name}</span>
                            <span className="text-muted-foreground">
                              {formatDateTime(reader.opened_at)}, version {reader.number}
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
                title="Edit document"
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
                save="Save changes"
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/documents/{documentId}", {
                      params,
                      body: { ...values, version: open.document.version },
                    }),
                  );
                  await finish("Changes saved.");
                }}
              >
                {(form) => <Fields form={form} />}
              </FormDialog>
            )}
            {open?.name === "file" && (
              <FileDialog
                title={open.document.file ? "Add a new version" : "Add the file"}
                save="Add the file"
                onClose={close}
                onSend={async (form) => {
                  await upload(document.id, form);
                  await finish("The file was added.");
                }}
              />
            )}
            {open?.name === "withdraw" && (
              <ReasonDialog
                title="Withdraw this document?"
                confirm="Withdraw"
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/documents/{documentId}/withdraw", { params, body: { reason } }),
                  );
                  await finish("The document was withdrawn.");
                }}
              >
                <p>Readers no longer see it. The office keeps it, with your reason.</p>
              </ReasonDialog>
            )}
            {open?.name === "restore" && (
              <ActionDialog
                title="Bring this document back?"
                confirm="Bring it back"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/documents/{documentId}/restore", { params }));
                  await finish("The document is back.");
                }}
              >
                <p>These can open it again: {lowerFirst(readersOf(open.document))}.</p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
