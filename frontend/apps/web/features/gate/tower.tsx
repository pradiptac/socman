"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";

import { Done } from "@/components/forms";
import { Button, Empty, Loaded, Notice, Panel, Section } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { big, Board, EndShift, useDesk, Who, type Shift } from "./board";
import { CodeField, type Code } from "./code-field";
import { ParcelDialog, ParcelsHere, type ParcelOpen } from "./desk-parcels";
import { VehicleCheck } from "./more";
import { PlacesToday } from "./places-today";
import { ReportIncident } from "./report-incident";
import { atTime, people } from "./words";

/** The desk at the door of a building. Whoever stands here came in at a gate, and nobody comes in here. */
export function TowerDesk({ shift }: { shift: Shift }) {
  const gateId = shift.gate_id;
  const client = useQueryClient();
  const { open, done, show, close, finish } = useDialogs<
    { name: "end" | "incident" | "vehicle" } | ParcelOpen
  >();
  const desk = useDesk(gateId);
  const check = useMutation({
    mutationFn: async (who: Code | { visit_id: string }) =>
      (
        await call(
          api.POST("/gates/{gateId}/tower-checks", { params: { path: { gateId } }, body: who }),
        )
      ).data,
    onSuccess: () => client.invalidateQueries({ queryKey: ["desk", gateId] }),
  });
  const found = check.data;
  return (
    <div className="space-y-8">
      <Board shift={shift} onEnd={() => show({ name: "end" })} />
      <Done message={done} />
      <Panel className="p-4 sm:p-6">
        <CodeField
          label={t("Code of the visitor")}
          hint={t("Six digits, or the QR code. It says whether the visitor came in at a gate.")}
          busy={check.isPending}
          onCode={check.mutate}
        >
          {check.error && !check.isPending && (
            <Notice tone="error">
              <span className="text-lg font-semibold">{errorMessage(check.error)}</span>
            </Notice>
          )}
          {found && !check.isPending && (
            <Notice tone={found.here ? "info" : "warning"}>
              <p className="text-xl font-semibold">
                {found.here
                  ? t("{visitor_name} is right here: {units}", {
                      visitor_name: found.visitor_name,
                      units: found.units,
                    })
                  : t(
                      "{visitor_name} said at the gate that they go to {units}, not to this building.",
                      { visitor_name: found.visitor_name, units: found.units || t("the society") },
                    )}
              </p>
              <p>
                {t("{value}, came in at {value2}. That they came by was recorded.", {
                  value: people(found.party_size),
                  value2: atTime(found.entered_at),
                })}
              </p>
            </Notice>
          )}
        </CodeField>
        <div className="mt-6 grid gap-3 border-t border-border pt-6 sm:grid-cols-3">
          <Button className={big} onClick={() => show({ name: "take-in" })}>
            {t("Take in a parcel")}
          </Button>
          <Button className={big} onClick={() => show({ name: "vehicle" })}>
            {t("Whose vehicle is this?")}
          </Button>
          <Button className={big} onClick={() => show({ name: "incident" })}>
            {t("Report an incident")}
          </Button>
        </div>
      </Panel>
      <Section title={t("On the way to this building")}>
        <Loaded query={desk}>
          {({ visits }) => {
            const here = visits.filter((visit) => visit.here && visit.status === "inside");
            return (
              <Panel>
                {here.length === 0 ? (
                  <Empty>{t("No visitor of this building is inside.")}</Empty>
                ) : (
                  <ul className="divide-y divide-border">
                    {here.map((visit) => (
                      <li
                        key={visit.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                      >
                        <Who visit={visit} />
                        <Button
                          busy={check.isPending}
                          onClick={() => check.mutate({ visit_id: visit.id })}
                        >
                          {t("Came by")}
                          <span className="sr-only">: {visit.visitor_name}</span>
                        </Button>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            );
          }}
        </Loaded>
      </Section>
      <PlacesToday gateId={gateId} />
      <ParcelsHere gateId={gateId} onShow={(name, parcel) => show({ name, parcel })} />
      {open?.name === "end" && <EndShift onClose={close} onDone={finish} />}
      {open?.name === "vehicle" && <VehicleCheck gateId={gateId} onClose={close} />}
      {open?.name === "incident" && (
        <ReportIncident
          gateId={gateId}
          onClose={close}
          onDone={() => finish(t("The incident was reported. You find it under “Incidents”."))}
        />
      )}
      {(open?.name === "take-in" || open?.name === "hand-over" || open?.name === "return") && (
        <ParcelDialog gateId={gateId} open={open} onClose={close} onDone={finish} />
      )}
    </div>
  );
}
