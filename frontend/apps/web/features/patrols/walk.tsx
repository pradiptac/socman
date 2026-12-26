"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, TextArea } from "@/components/forms";
import { Button, FormError, Loaded, Notice, PageHeader } from "@/components/ui";
import { Scanner } from "@/features/gate/code-field";
import { useMyShift } from "@/features/gate/gate";
import { toTime } from "@/features/visitors/schedule";
import { api, call, errorMessage } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { RoundPoints } from "./round";
import { pointsOf, readPointCode } from "./words";

const endForm = z.object({ note: optionalText(1000) });
const big = "min-h-14 w-full text-lg";

/** What a guard carries on a phone while walking. */
export function PatrolWalk() {
  const shift = useMyShift();
  return (
    <Loaded query={shift}>
      {({ shift }) =>
        shift ? (
          <Walk gateId={shift.gate_id} />
        ) : (
          <>
            <PageHeader title={t("Patrol")} />
            <Notice>
              {tx(
                "Start your shift first. <1>Go to the gate</1>",
                {},
                {
                  1: (inner) => (
                    <Link href="/gate" className="link">
                      {inner}
                    </Link>
                  ),
                },
              )}
            </Notice>
          </>
        )
      }
    </Loaded>
  );
}

function Walk({ gateId }: { gateId: string }) {
  const client = useQueryClient();
  const at = { params: { path: { gateId } } };
  const [scanning, setScanning] = useState(false);
  const { open, done, show, close, finish } = useDialogs<{ name: "end" }>();
  const query = useQuery({
    queryKey: ["patrols", gateId],
    queryFn: async () => (await call(api.GET("/gates/{gateId}/patrols", at))).data,
    staleTime: 0,
  });
  const start = useMutation({
    mutationFn: (id: string) =>
      call(api.POST("/gates/{gateId}/patrols", { ...at, body: { patrol_route_id: id } })),
    onSuccess: () => client.invalidateQueries({ queryKey: ["patrols", gateId] }),
  });
  const scan = useMutation({
    mutationFn: (token: string) =>
      call(api.POST("/gates/{gateId}/patrol-scans", { ...at, body: { token } })),
    onSuccess: () => client.invalidateQueries({ queryKey: ["patrols", gateId] }),
  });
  return (
    <Loaded query={query}>
      {({ routes, round }) => {
        if (!round) {
          return (
            <>
              <PageHeader
                title={t("Patrol")}
                intro={t("Choose a round and scan the code at each point, in any order.")}
              />
              <Done message={done} />
              <FormError message={start.error ? errorMessage(start.error) : undefined} />
              {routes.length === 0 ? (
                <Notice>{t("There is no patrol to walk. The supervisor can add one.")}</Notice>
              ) : (
                <ul className="grid gap-4 sm:grid-cols-2">
                  {routes.map((route) => (
                    <li key={route.id}>
                      <Button
                        variant="primary"
                        busy={start.isPending}
                        className="min-h-24 w-full flex-col text-2xl"
                        onClick={() => start.mutate(route.id)}
                      >
                        <span>{t("Start {name}", { name: route.name })}</span>
                        {route.due_minutes.length > 0 && (
                          <span className="text-base font-normal">
                            {route.due_minutes.map(toTime).join(", ")}
                          </span>
                        )}
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </>
          );
        }
        const scanned = round.points.filter((point) => point.scanned_at).length;
        return (
          <>
            <PageHeader
              title={round.route_name}
              intro={t("{value} so far.", { value: pointsOf(scanned, round.points.length) })}
            />
            <div className="space-y-6">
              <FormError message={scan.error ? errorMessage(scan.error) : undefined} />
              {scan.isSuccess && (
                <Notice>
                  {scanned === round.points.length
                    ? t("That was the last point. You can end the round.")
                    : t("The point was recorded.")}
                </Notice>
              )}
              <Button
                variant={scanned === round.points.length ? "secondary" : "primary"}
                className={big}
                busy={scan.isPending}
                onClick={() => {
                  scan.reset();
                  setScanning(true);
                }}
              >
                {t("Scan the code of a point")}
              </Button>
              <RoundPoints points={round.points} />
              <Button
                variant={scanned === round.points.length ? "primary" : "secondary"}
                className={big}
                onClick={() => show({ name: "end" })}
              >
                {t("End the round")}
              </Button>
            </div>
            {scanning && (
              <Scanner
                accepts={(read) => !!readPointCode(read)}
                otherwise={t("This is not the code of a patrol point.")}
                byHand={t("tell the supervisor")}
                onClose={() => setScanning(false)}
                onRead={(read) => {
                  const token = readPointCode(read);
                  setScanning(false);
                  if (token) scan.mutate(token);
                }}
              />
            )}
            {open && (
              <FormDialog
                title={t("End the round?")}
                schema={endForm}
                defaults={{ note: "" }}
                save={t("End the round")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/gates/{gateId}/patrol-end", { ...at, body }));
                  scan.reset();
                  await finish(t("The round has ended."));
                }}
              >
                {(form) => (
                  <>
                    {scanned < round.points.length && (
                      <p>
                        {t("{value} were scanned. The supervisor is told, so say why.", {
                          value: pointsOf(scanned, round.points.length),
                        })}
                      </p>
                    )}
                    <TextArea
                      form={form}
                      name="note"
                      label={t("Note (optional)")}
                      hint={t("Such as “The pump room was locked”.")}
                      rows={3}
                    />
                  </>
                )}
              </FormDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
