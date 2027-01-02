"use client";

import { useQuery } from "@tanstack/react-query";
import { MessageSquareWarning } from "lucide-react";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Field, Loaded, PageHeader, Panel, Prose } from "@/components/ui";
import { api, call, errorMessage, type Me } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

const form = z.object({ words: text(2000) });

/** At the foot of every screen. Our own staff have nobody above them to report to. */
export function ReportProblem({ me }: { me: Me }) {
  const page = usePathname();
  const { open, done, show, close, finish } = useDialogs<{ name: "report" }>();
  const [sentOn, setSentOn] = useState(page);
  const { kind, support_until } = me.context;
  if (support_until || (kind !== "society" && kind !== "tenant")) return null;
  return (
    <div className="border-t border-border pt-4 print:hidden">
      <Done message={sentOn === page ? done : undefined} />
      <Button variant="quiet" onClick={() => show({ name: "report" })}>
        <MessageSquareWarning aria-hidden />
        {t("Report a problem")}
      </Button>
      {open && (
        <Report
          page={page}
          office={kind === "society"}
          onClose={close}
          onDone={(message) => {
            setSentOn(page);
            return finish(message);
          }}
        />
      )}
    </div>
  );
}

function Report({
  page,
  office,
  onClose,
  onDone,
}: {
  page: string;
  /** Whether it goes to the office of a society, and not straight to those who run the application. */
  office: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [picture, setPicture] = useState<File>();
  const [wrong, setWrong] = useState<string>();
  return (
    <FormDialog
      title={t("Report a problem")}
      schema={form}
      defaults={{ words: "" }}
      save={t("Send the report")}
      onClose={onClose}
      onSave={async ({ words }) => {
        if (wrong) return;
        const { data } = await call(api.POST("/me/problems", { body: { page, words } }));
        let message = office
          ? t("Your report is with the office. You find the answer under Your reports.")
          : t("Your report was sent. You find the answer under Your reports.");
        if (picture) {
          const body = new FormData();
          body.append("file", picture);
          try {
            await call(
              api.POST("/me/problems/{problemId}/picture", {
                params: { path: { problemId: data.id } },
                body: { file: "" },
                bodySerializer: () => body, // The form is what is sent.
              }),
            );
          } catch (error) {
            // The words have arrived, so sending all of it again would only make two reports.
            message = t("Your report was sent, but without the picture. {reason}", {
              reason: errorMessage(error),
            });
          }
        }
        await onDone(message);
      }}
    >
      {(fields) => (
        <>
          <p>
            {office
              ? t(
                  "For something in this application that does not work or is hard to understand. The office of your society reads it. For repairs in the building, write a maintenance request.",
                )
              : t(
                  "For something in this application that does not work or is hard to understand. Those who run it read it.",
                )}
          </p>
          <TextArea
            form={fields}
            name="words"
            label={t("What happened?")}
            hint={t("What did you do, and what did you expect? Do not write passwords.")}
            rows={5}
          />
          {office && (
            <Field
              label={t("Picture (optional)")}
              hint={t("Such as a screenshot. JPEG or PNG, up to 10 MB.")}
              error={wrong}
            >
              {(props) => (
                <input
                  type="file"
                  accept="image/jpeg,image/png"
                  {...props}
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    setPicture(file);
                    setWrong(
                      !file
                        ? undefined
                        : !/^image\/(jpeg|png)$/.test(file.type)
                          ? t("Choose a JPEG or PNG file.")
                          : file.size > 10 * 1024 * 1024
                            ? t("Choose a file of at most 10 MB.")
                            : undefined,
                    );
                  }}
                />
              )}
            </Field>
          )}
          <p className="text-sm text-muted-foreground">
            {t(
              "Your name, the address of this screen and the time go with it. What is on the screen does not.",
            )}
          </p>
        </>
      )}
    </FormDialog>
  );
}

/** What the person reported in this workspace, and what came of it. */
export function MyReports() {
  const reports = useQuery({
    queryKey: ["my-reports"],
    staleTime: 0,
    queryFn: async () => (await call(api.GET("/me/problems"))).data,
  });
  return (
    <>
      <PageHeader
        title={t("Your reports")}
        intro={t(
          "Problems with this application that you reported. To report one, go to the screen where it happened and choose “Report a problem” at its end.",
        )}
      />
      <Loaded query={reports}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("You have not reported anything.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => (
                  <li key={row.id} className="space-y-2 px-4 py-4">
                    <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
                      <Badge attention={row.status === "open"}>
                        {row.status === "open" ? t("Waits for an answer") : t("Answered")}
                      </Badge>
                      {formatDateTime(row.created_at)}
                      {row.has_picture && <span>{t("With a picture")}</span>}
                    </p>
                    <Prose>{row.words}</Prose>
                    {row.answer && (
                      <div className="rounded-lg bg-muted px-4 py-3">
                        <p className="text-sm font-medium">{t("Answer")}</p>
                        <Prose>{row.answer}</Prose>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
    </>
  );
}
