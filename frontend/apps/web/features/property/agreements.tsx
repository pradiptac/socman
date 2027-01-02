"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { Done, FormDialog, Input, ReasonDialog } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import { Badge, Button, Empty, Loaded, Panel, Section } from "@/components/ui";
import { api, call, type RentalAgreement, type Unit } from "@/lib/api/client";
import { day, optionalText } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

/** How many days an agreement still runs, if that is no more than 60. Below zero it is over. */
export function ending(on: string): number | null {
  const days = Math.round((Date.parse(on) - Date.parse(today())) / 86_400_000);
  return days <= 60 ? days : null;
}

type Open = { name: "add" } | { name: "file" | "remove"; agreement: RentalAgreement };

/** The office enters them. An owner and the main contact of the household read their own. */
export function Agreements({ unit }: { unit: Unit }) {
  const { may } = useCurrent();
  const manages = may("property.agreement.manage");
  const { open, done, show, close, finish } = useDialogs<Open>();
  const query = useQuery({
    queryKey: ["unit-agreements", unit.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/units/{unitId}/rental-agreements", { params: { path: { unitId: unit.id } } }),
        )
      ).data,
  });
  const use = unit.occupancy?.occupancy_type;
  const isLet = use === "rented" || use === "commercial";
  // Most homes have none, and then there is nothing to say about it.
  if (query.data?.length === 0 && !(manages && isLet)) return null;
  return (
    <Section
      title={t("Rental agreement")}
      action={
        manages &&
        isLet && <Button onClick={() => show({ name: "add" })}>{t("Enter an agreement")}</Button>
      }
    >
      <Done message={done} />
      <Loaded query={query}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No agreement is entered for this home.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((agreement) => {
                  const about = t("until {ends_on}", { ends_on: formatDay(agreement.ends_on) });
                  const left = ending(agreement.ends_on);
                  return (
                    <li
                      key={agreement.id}
                      className="flex flex-wrap items-start justify-between gap-x-6 gap-y-1 px-4 py-3"
                    >
                      <div>
                        <p className="flex flex-wrap items-center gap-x-3">
                          <span className="font-semibold">
                            {t("{starts_on} to {ends_on}", {
                              starts_on: formatDay(agreement.starts_on),
                              ends_on: formatDay(agreement.ends_on),
                            })}
                          </span>
                          {agreement.removed_at ? (
                            <Badge>{t("Entered by mistake")}</Badge>
                          ) : (
                            left !== null && (
                              <Badge attention={left >= 0}>
                                {left < 0 ? t("Over") : t("Ends soon")}
                              </Badge>
                            )
                          )}
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {[
                            agreement.tenant_name,
                            agreement.created_by &&
                              t("entered by {created_by}", { created_by: agreement.created_by }),
                          ]
                            .filter(Boolean)
                            .join(", ")}
                        </p>
                        {agreement.note && <p>{agreement.note}</p>}
                        {agreement.removed_reason && <p>{agreement.removed_reason}</p>}
                      </div>
                      <div className="flex flex-wrap gap-x-4">
                        {agreement.file_name ? (
                          <OpenFile
                            words={t("Open the agreement")}
                            about={about}
                            read={() =>
                              call(
                                api.GET("/rental-agreements/{agreementId}/file", {
                                  params: { path: { agreementId: agreement.id } },
                                }),
                              )
                            }
                          />
                        ) : (
                          manages &&
                          !agreement.removed_at && (
                            <Button
                              variant="quiet"
                              onClick={() => show({ name: "file", agreement })}
                            >
                              {t("Attach the signed copy")}
                              <span className="sr-only"> {about}</span>
                            </Button>
                          )
                        )}
                        {manages && !agreement.removed_at && (
                          <Button
                            variant="quiet"
                            onClick={() => show({ name: "remove", agreement })}
                          >
                            {t("Remove")}
                            <span className="sr-only">
                              {" "}
                              {t("the agreement {about}", { about })}
                            </span>
                          </Button>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
      {open?.name === "add" && (
        <FormDialog
          title={t("Enter the rental agreement of {code}", { code: unit.code })}
          schema={agreementForm}
          defaults={{ starts_on: "", ends_on: "", note: "" }}
          save={t("Save agreement")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/units/{unitId}/rental-agreements", {
                params: { path: { unitId: unit.id } },
                body,
              }),
            );
            await finish(t("The agreement was entered. You can attach the signed copy now."));
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "It belongs to the household that rents this home in that time. The owner and the main contact of the household can read it, except for your note.",
                )}
              </p>
              <div className="grid gap-4 sm:grid-cols-2">
                <Input form={form} name="starts_on" type="date" label={t("First day")} />
                <Input
                  form={form}
                  name="ends_on"
                  type="date"
                  label={t("Last day")}
                  hint={t("Nobody has to move out by it. It only reminds.")}
                />
              </div>
              <Input form={form} name="note" label={t("Note for the office (optional)")} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "file" && (
        <FileDialog
          title={t("Attach the signed copy")}
          save={t("Attach")}
          onClose={close}
          onSend={async (form) => {
            await call(
              api.PUT("/rental-agreements/{agreementId}/file", {
                params: { path: { agreementId: open.agreement.id } },
                body: { file: "" }, // The type describes a file as text. The form is what is sent.
                bodySerializer: () => form,
              }),
            );
            await finish(t("The signed copy was attached."));
          }}
        >
          <p>
            {t(
              "It cannot be replaced later. The office, the owner and the main contact of the household can open it, and the audit trail records each time.",
            )}
          </p>
        </FileDialog>
      )}
      {open?.name === "remove" && (
        <ReasonDialog
          title={t("Remove this agreement?")}
          confirm={t("Remove")}
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/rental-agreements/{agreementId}/remove", {
                params: { path: { agreementId: open.agreement.id } },
                body: { reason },
              }),
            );
            await finish(t("The agreement was removed."));
          }}
        >
          <p>
            {t(
              "For one that was entered by mistake. The owner and the tenant no longer see it, and nobody is reminded. The office still sees that it was here.",
            )}
          </p>
        </ReasonDialog>
      )}
    </Section>
  );
}

const agreementForm = z
  .object({ starts_on: day, ends_on: day, note: optionalText(500) })
  .refine((values) => values.ends_on > values.starts_on, {
    path: ["ends_on"],
    error: () => t("Choose a day after the first one."),
  });
