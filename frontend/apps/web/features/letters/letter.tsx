"use client";

import { QRCodeSVG } from "qrcode.react";
import { useQuery } from "@tanstack/react-query";

import { ActionDialog, Done } from "@/components/forms";
import { SocietyLogo } from "@/components/society-logo";
import { Badge, Button, Facts, Loaded, Notice, PageHeader, Panel, Prose } from "@/components/ui";
import { PrintButton } from "@/features/finance/sheet";
import { api, call, type Letter } from "@/lib/api/client";
import { formatDateTime, formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { Decide } from "./decide";
import { letterStatus } from "./words";

export function LetterDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "withdraw" }>();
  const params = { path: { letterId: id } };
  const query = useQuery({
    queryKey: ["letter", id],
    queryFn: async () => (await call(api.GET("/letters/{letterId}", { params }))).data,
  });
  return (
    <Loaded query={query}>
      {(letter) => {
        const [words, waits] = letterStatus[letter.status];
        return (
          <>
            <div className="print:hidden">
              <PageHeader
                title={letter.title}
                intro={t("For {name}, {home}", { name: letter.name, home: letter.unit_code })}
                action={
                  <div className="flex flex-wrap gap-3">
                    {letter.status === "issued" && <PrintButton />}
                    {letter.can_withdraw && !me.context.read_only && (
                      <Button onClick={() => show({ name: "withdraw" })}>
                        {t("I no longer need it")}
                      </Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="mb-6 space-y-4">
                <Badge attention={waits}>{words}</Badge>
                <Facts
                  items={[
                    [
                      t("Asked for"),
                      t("{name}, {when}", {
                        name: letter.requested_by,
                        when: formatDateTime(letter.requested_at),
                      }),
                    ],
                    ...(letter.decided_at
                      ? [
                          [
                            t("Answered"),
                            t("{name}, {when}", {
                              name: letter.decided_by,
                              when: formatDateTime(letter.decided_at),
                            }),
                          ] as [string, string],
                        ]
                      : []),
                    ...(letter.cancelled_at
                      ? [
                          [
                            t("No longer counts since"),
                            t("{name}, {when}", {
                              name: letter.cancelled_by,
                              when: formatDateTime(letter.cancelled_at),
                            }),
                          ] as [string, string],
                        ]
                      : []),
                  ]}
                />
                {letter.reason && (
                  <Notice tone="warning">
                    {t("Reason of the office: {reason}", { reason: letter.reason })}
                  </Notice>
                )}
                {letter.details && (
                  <div>
                    <p className="text-sm text-muted-foreground">{t("What it has to say")}</p>
                    <Prose>{letter.details}</Prose>
                  </div>
                )}
              </div>
              {/* It stays after the last decision, to say what was done. */}
              {me.permissions.includes("society.letter.manage") && !me.context.read_only && (
                <Decide letter={letter} />
              )}
            </div>
            {letter.body && letter.status === "issued" && <Paper letter={letter} />}
            {letter.body && letter.status === "cancelled" && (
              <Panel className="max-w-3xl p-6 print:hidden">
                <Prose>{letter.body}</Prose>
              </Panel>
            )}
            {open && (
              <ActionDialog
                title={t("Take this back?")}
                confirm={t("Take it back")}
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/letters/{letterId}/withdraw", { params }));
                  await finish(t("The office need not write this letter any more."));
                }}
              >
                <p>{t("You can ask for it again at any time.")}</p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

/** The letter as it is printed. The browser makes the PDF, which writes every script of India correctly. */
function Paper({ letter }: { letter: Letter }) {
  const { head } = letter;
  const { me } = useCurrent();
  const address = Object.values(head.address ?? {}).filter(
    (line): line is string => typeof line === "string" && line !== "",
  );
  return (
    <Panel className="max-w-3xl p-6 sm:p-10 print:max-w-none print:border-0 print:p-0 print:shadow-none">
      <div className="mb-8 flex flex-wrap items-start justify-between gap-x-8 gap-y-4 border-b-2 border-foreground pb-4">
        <div>
          <p className="text-xl font-semibold">{head.registered_name ?? head.society}</p>
          {address.length > 0 && <p className="text-sm">{address.join(", ")}</p>}
          {head.registration_number && (
            <p className="text-sm">
              {t("Registration number {registration_number}", {
                registration_number: head.registration_number,
              })}
            </p>
          )}
        </div>
        <SocietyLogo
          society={{ id: me.context.society_id, logo_id: me.context.logo_id }}
          className="max-h-20 max-w-48 object-contain"
        />
      </div>
      <p className="mb-6 flex flex-wrap justify-between gap-x-8 gap-y-1">
        <span>{t("Number {number}", { number: letter.number })}</span>
        <span>{formatDay(letter.issued_on!)}</span>
      </p>
      <h2 className="mb-6 text-2xl">{letter.title}</h2>
      <p className="break-words whitespace-pre-line">{letter.body}</p>
      {letter.valid_until && (
        <p className="mt-6">
          {t("This letter is valid until {date}.", { date: formatDay(letter.valid_until) })}
        </p>
      )}
      <div className="mt-16 flex flex-wrap items-end justify-between gap-8 break-inside-avoid">
        <div className="flex items-center gap-4">
          <QRCodeSVG
            value={`${window.location.origin}/check-letter#${letter.check_code}`}
            size={112}
            marginSize={2}
            title={t("Code to check this letter")}
          />
          <p className="max-w-52 text-sm">
            {t("Scan this to see whether the letter is genuine and still valid.")}
          </p>
        </div>
        <p className="min-w-56 border-t border-foreground pt-2 text-sm">
          {t("For {society}", { society: head.registered_name ?? head.society })}
        </p>
      </div>
    </Panel>
  );
}
