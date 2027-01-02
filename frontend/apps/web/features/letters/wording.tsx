"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, TextArea, Tick } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, PageHeader, Panel, Prose } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type LetterTemplate } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { useTemplates } from "./letters";
import { letterKinds } from "./words";

/** A place to begin. What a society may certify, and how, only the office can say. */
const suggested = (kind: LetterTemplate["kind"]): { title: string; body: string } =>
  ({
    no_dues: {
      title: t("No dues letter"),
      body: t(
        "According to the accounts of {society}, nothing is unpaid for the home {home} on {date}.\n\n{details}",
      ),
    },
    residence: {
      title: t("Proof of residence"),
      body: t(
        "According to the records of {society}, {name} lives in the home {home}. This letter is given on request.\n\n{details}",
      ),
    },
    permission: {
      title: t("Permission for work in a home"),
      body: t(
        "{society} allows {name} the following work in the home {home}:\n\n{details}\n\nThe rules of the society for work in homes apply.",
      ),
    },
    other: { title: "", body: "" },
  })[kind];

const status: Record<LetterTemplate["status"], () => [string, boolean]> = {
  draft: () => [t("Not confirmed yet"), true],
  active: () => [t("In use"), false],
  retired: () => [t("No longer used"), false],
};

export function Wording() {
  const { may, societyId } = useCurrent();
  const templates = useTemplates();
  const { open, done, show, close, finish } = useDialogs<
    { name: "new" } | { name: "edit" | "confirm" | "retire"; of: LetterTemplate }
  >();
  const acts = may("society.letter.manage");
  const gaps = t(
    "These are filled in by themselves: {name} the person, {home} the home, {society} the society, {date} today, {details} what the person wrote.",
  );
  return (
    <>
      <p className="mb-4">
        <Link href="/letters" className="link">
          {t("All letters")}
        </Link>
      </p>
      <PageHeader
        title={t("Wording of letters")}
        intro={t(
          "What your letters say. People can ask for a letter once its wording is confirmed.",
        )}
        action={
          acts && (
            <Button variant="primary" onClick={() => show({ name: "new" })}>
              <Plus aria-hidden />
              {t("Add a letter")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <div className="mb-6">
        <Notice tone="info">
          {t(
            "Our texts are only a place to begin. Whether a letter is enough for a bank or an authority, your adviser can say.",
          )}
        </Notice>
      </div>
      <Loaded query={templates}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There is no letter yet.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => {
                  const [words, waits] = status[row.status]();
                  return (
                    <li key={row.id} className="space-y-3 px-4 py-4">
                      <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <strong>{row.title}</strong>
                        <Badge attention={waits}>{words}</Badge>
                        <span className="text-sm text-muted-foreground">
                          {row.may_ask
                            ? t("Residents can ask for it")
                            : t("Only the office writes it")}
                          {row.status === "active" &&
                            row.confirmed_at &&
                            t(", confirmed by {name} on {date}", {
                              name: row.confirmed_by,
                              date: formatDate(row.confirmed_at),
                            })}
                        </span>
                      </p>
                      {row.body && <Prose>{row.body}</Prose>}
                      {acts && row.status !== "retired" && (
                        <div className="flex flex-wrap gap-3">
                          {row.status === "draft" && (
                            <Button
                              variant="primary"
                              onClick={() => show({ name: "confirm", of: row })}
                            >
                              {t("Confirm")}
                              <span className="sr-only"> {row.title}</span>
                            </Button>
                          )}
                          <Button onClick={() => show({ name: "edit", of: row })}>
                            {t("Change")}
                            <span className="sr-only"> {row.title}</span>
                          </Button>
                          <Button variant="quiet" onClick={() => show({ name: "retire", of: row })}>
                            {t("Stop using it")}
                            <span className="sr-only"> {row.title}</span>
                          </Button>
                        </div>
                      )}
                    </li>
                  );
                })}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
      {open?.name === "new" && (
        <FormDialog
          title={t("Add a letter")}
          schema={z.object({
            kind: z.enum(codesOf(letterKinds)),
            title: text(120),
            body: text(6000),
            may_ask: z.boolean(),
          })}
          defaults={{ kind: "no_dues", ...suggested("no_dues"), may_ask: true }}
          save={t("Save the draft")}
          onClose={close}
          onSave={async (body, key) => {
            await call(
              api.POST("/societies/{societyId}/letter-templates", {
                params: { path: { societyId }, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            await finish(t("The draft was saved. Confirm it when the words are right."));
          }}
        >
          {(form) => (
            <>
              <Select
                form={form}
                name="kind"
                label={t("Kind")}
                hint={t("A letter that nothing is unpaid is only issued when that is true.")}
                options={choices(letterKinds)}
                onPick={(kind) => {
                  const words = suggested(kind as LetterTemplate["kind"]);
                  form.setValue("title", words.title);
                  form.setValue("body", words.body);
                }}
              />
              <Input form={form} name="title" label={t("Title")} />
              <TextArea
                form={form}
                name="body"
                label={t("Text of the letter")}
                hint={gaps}
                rows={9}
              />
              <Tick form={form} name="may_ask" label={t("Residents can ask for it")} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "edit" && (
        <FormDialog
          title={t("Change this letter")}
          schema={z.object({ title: text(120), body: text(6000), may_ask: z.boolean() })}
          defaults={{ title: open.of.title, body: open.of.body ?? "", may_ask: open.of.may_ask }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/letter-templates/{letterTemplateId}", {
                params: { path: { letterTemplateId: open.of.id } },
                body: { ...values, version: open.of.version },
              }),
            );
            await finish(t("Saved. Changed words have to be confirmed again."));
          }}
        >
          {(form) => (
            <>
              <p>{t("Letters that were issued before stay as they are.")}</p>
              <Input form={form} name="title" label={t("Title")} />
              <TextArea
                form={form}
                name="body"
                label={t("Text of the letter")}
                hint={gaps}
                rows={9}
              />
              <Tick form={form} name="may_ask" label={t("Residents can ask for it")} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "confirm" && (
        <ActionDialog
          title={t("Confirm these words?")}
          confirm={t("Confirm")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/letter-templates/{letterTemplateId}/confirm", {
                params: { path: { letterTemplateId: open.of.id } },
                body: { version: open.of.version },
              }),
            );
            await finish(t("The letter can be used now."));
          }}
        >
          <Prose>{open.of.body ?? ""}</Prose>
          <p>{t("Your name is kept as the one who confirmed them.")}</p>
        </ActionDialog>
      )}
      {open?.name === "retire" && (
        <ActionDialog
          title={t("Stop using this letter?")}
          confirm={t("Stop using it")}
          tone="danger"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/letter-templates/{letterTemplateId}/retire", {
                params: { path: { letterTemplateId: open.of.id } },
              }),
            );
            await finish(t("Nobody can ask for this letter any more."));
          }}
        >
          <p>{t("Letters that were issued before stay as they are.")}</p>
        </ActionDialog>
      )}
    </>
  );
}
