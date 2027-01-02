"use client";

import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, TextArea } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel, Prose } from "@/components/ui";
import { api, call, type PassedProblem } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { Filter } from "./filter";
import { Said } from "./problems";

/** For our own staff: what offices could not solve. Nobody is named. */
export function PassedProblems() {
  const { can } = useCurrent();
  const [open, setOpen] = useState(true);
  const list = usePages(["passed-problems", open], (cursor) =>
    call(api.GET("/platform/problems", { params: { query: { cursor, open } } })),
  );
  const dialogs = useDialogs<{ name: "answer"; of: PassedProblem }>();
  return (
    <>
      <PageHeader
        title={t("Reports from societies")}
        intro={t(
          "Problems with the application that an office passed on. You do not see who wrote them. The office reads your answer and tells the person.",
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
                  : t("No office has passed anything on yet.")}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => {
                  const who = [row.society_name, row.tenant_name].filter(Boolean).join(", ");
                  return (
                    <li key={row.id} className="space-y-3 px-4 py-4">
                      <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
                        <strong className="text-base text-foreground">{who}</strong>
                        {row.answered_at ? (
                          <Badge>{t("Answered")}</Badge>
                        ) : (
                          <Badge attention>{t("Waits for an answer")}</Badge>
                        )}
                        {formatDateTime(row.created_at)}
                        <span className="break-all">{row.page}</span>
                      </p>
                      <Prose>{row.words}</Prose>
                      {row.note && <Said title={t("Note of the office")}>{row.note}</Said>}
                      {row.answer && (
                        <Said
                          title={t("Answer by {name}, {when}", {
                            name: row.answered_by,
                            when: formatDateTime(row.answered_at!),
                          })}
                        >
                          {row.answer}
                        </Said>
                      )}
                      <div className="flex flex-wrap items-start gap-3">
                        {row.has_picture && (
                          <OpenFile
                            words={t("Open the picture")}
                            about={t("of {name}", { name: who })}
                            read={() =>
                              call(
                                api.GET("/platform/problems/{problemId}/picture", {
                                  params: { path: { problemId: row.id } },
                                }),
                              )
                            }
                          />
                        )}
                        {can("platform.support.request") && !row.answered_at && (
                          <Button
                            variant="primary"
                            onClick={() => dialogs.show({ name: "answer", of: row })}
                          >
                            {t("Answer")}
                            <span className="sr-only"> {who}</span>
                          </Button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
            <LoadMore query={list} />
          </Panel>
        )}
      </Loaded>
      {dialogs.open && (
        <FormDialog
          title={t("Answer this report")}
          schema={z.object({ answer: text(1000) })}
          defaults={{ answer: "" }}
          save={t("Send the answer")}
          onClose={dialogs.close}
          onSave={async (body) => {
            await call(
              api.POST("/platform/problems/{problemId}/answer", {
                params: { path: { problemId: dialogs.open!.of.id } },
                body,
              }),
            );
            await dialogs.finish(t("The answer was sent."));
          }}
        >
          {(form) => (
            <>
              <Prose>{dialogs.open!.of.words}</Prose>
              <TextArea form={form} name="answer" label={t("Answer")} rows={4} />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}
