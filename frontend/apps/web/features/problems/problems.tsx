"use client";

import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, TextArea, Tick } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel, Prose } from "@/components/ui";
import { api, call, type Problem } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { Filter } from "./filter";

/** For the office: what people say does not work in the application. */
export function Problems() {
  const { societyId, may } = useCurrent();
  const [open, setOpen] = useState(true);
  const list = usePages(["problems", societyId, open], (cursor) =>
    call(
      api.GET("/societies/{societyId}/problems", {
        params: { path: { societyId }, query: { cursor, open } },
      }),
    ),
  );
  const dialogs = useDialogs<{ name: "close" | "pass"; of: Problem }>();
  const acts = may("society.problem.manage");
  return (
    <>
      <PageHeader
        title={t("Reported problems")}
        intro={t(
          "What residents, guards and colleagues say does not work in this application. Answer them here. What you cannot solve, pass on to those who run it.",
        )}
      />
      <Done message={dialogs.done} />
      <Filter open={open} onChange={setOpen} />
      <Loaded query={list}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {open
                  ? t("No report waits for an answer.")
                  : t("Nobody has reported a problem yet.")}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => (
                  <li key={row.id} className="space-y-3 px-4 py-4">
                    <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
                      <strong className="text-base text-foreground">{row.reported_by}</strong>
                      {row.status === "open" ? (
                        <Badge attention>{t("Waits for an answer")}</Badge>
                      ) : (
                        <Badge>{t("Answered")}</Badge>
                      )}
                      {row.passed_on_at && <Badge>{t("Passed on")}</Badge>}
                      {formatDateTime(row.created_at)}
                      <Link href={row.page} className="link">
                        {t("Open the screen")}
                        <span className="sr-only"> {row.page}</span>
                      </Link>
                    </p>
                    <Prose>{row.words}</Prose>
                    {row.passed_note && (
                      <Said title={t("What you added when you passed it on")}>
                        {row.passed_note}
                      </Said>
                    )}
                    {row.our_answer && (
                      <Said title={t("Answer of those who run the application")}>
                        {row.our_answer}
                      </Said>
                    )}
                    {row.answer && (
                      <Said
                        title={t("Answer by {name}, {when}", {
                          name: row.closed_by,
                          when: formatDateTime(row.closed_at!),
                        })}
                      >
                        {row.answer}
                      </Said>
                    )}
                    <div className="flex flex-wrap items-start gap-3">
                      {row.has_picture && (
                        <OpenFile
                          words={t("Open the picture")}
                          about={t("of {name}", { name: row.reported_by })}
                          read={() =>
                            call(
                              api.GET("/problems/{problemId}/picture", {
                                params: { path: { problemId: row.id } },
                              }),
                            )
                          }
                        />
                      )}
                      {acts && !row.passed_on_at && (
                        <Button onClick={() => dialogs.show({ name: "pass", of: row })}>
                          {t("Pass on")}
                          <span className="sr-only">
                            {" "}
                            {t("the report of {name}", { name: row.reported_by })}
                          </span>
                        </Button>
                      )}
                      {acts && row.status === "open" && (
                        <Button
                          variant="primary"
                          onClick={() => dialogs.show({ name: "close", of: row })}
                        >
                          {t("Answer")}
                          <span className="sr-only"> {row.reported_by}</span>
                        </Button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={list} />
          </Panel>
        )}
      </Loaded>
      {dialogs.open?.name === "close" && (
        <FormDialog
          title={t("Answer {name}", { name: dialogs.open.of.reported_by })}
          schema={z.object({ answer: text(1000) })}
          defaults={{ answer: "" }}
          save={t("Send the answer")}
          onClose={dialogs.close}
          onSave={async (body) => {
            await call(
              api.POST("/problems/{problemId}/close", {
                params: { path: { problemId: dialogs.open!.of.id } },
                body,
              }),
            );
            await dialogs.finish(t("The answer was sent, and the report is closed."));
          }}
        >
          {(form) => (
            <TextArea
              form={form}
              name="answer"
              label={t("Answer")}
              hint={t("The person gets a message and reads it under Your reports.")}
              rows={4}
            />
          )}
        </FormDialog>
      )}
      {dialogs.open?.name === "pass" && (
        <PassOn of={dialogs.open.of} onClose={dialogs.close} onDone={dialogs.finish} />
      )}
    </>
  );
}

export function Said({ title, children }: { title: string; children: string }) {
  return (
    <div className="rounded-lg bg-muted px-4 py-3">
      <p className="text-sm font-medium">{title}</p>
      <Prose>{children}</Prose>
    </div>
  );
}

function PassOn({
  of,
  onClose,
  onDone,
}: {
  of: Problem;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Pass this report on?")}
      schema={z.object({ note: optionalText(1000), with_picture: z.boolean() })}
      defaults={{ note: "", with_picture: false }}
      save={t("Pass it on")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/problems/{problemId}/pass-on", {
            params: { path: { problemId: of.id } },
            body,
          }),
        );
        await onDone(t("The report was passed on. You get a message when there is an answer."));
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Those who run the application read these words, the address of the screen and the name of your society. They do not see who wrote it. Do not pass on a report that names people.",
            )}
          </p>
          <Prose>{of.words}</Prose>
          <TextArea form={form} name="note" label={t("What you want to add (optional)")} rows={3} />
          {of.has_picture && (
            <Tick
              form={form}
              name="with_picture"
              label={t("Show them the picture too")}
              hint={t("Look at it first. It may show names or amounts.")}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
