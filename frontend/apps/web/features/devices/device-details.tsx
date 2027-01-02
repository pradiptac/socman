"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog } from "@/components/forms";
import {
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { api, call, type ConnectedDevice, type PairingCode } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { openBarrier } from "./at-gate";
import { CodeDialog, DeviceState, placeOf, settings, SettingsFields } from "./devices";
import { deviceKinds, directions, openingOf, outcomeOf } from "./words";

type Open = { name: "edit" | "new-code" | "remove" | "open" } | { name: "code"; code: PairingCode };

const change = z.object(settings);

export function DeviceDetails({ id }: { id: string }) {
  const { may } = useCurrent();
  const router = useRouter();
  const client = useQueryClient();
  const path = { params: { path: { deviceId: id } } };
  const query = useQuery({
    queryKey: ["connected-device", id],
    queryFn: async () => (await call(api.GET("/connected-devices/{deviceId}", path))).data,
    refetchInterval: 15_000,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  const manages = may("integrations.device.manage");
  return (
    <Loaded query={query}>
      {(device) => (
        <>
          <PageHeader
            title={device.name}
            intro={`${deviceKinds[device.kind]}, ${placeOf(device)}`}
            action={
              <div className="flex flex-wrap gap-3">
                {device.kind === "barrier" && may("security.barrier.open") && (
                  <Button variant="primary" onClick={() => show({ name: "open" })}>
                    {t("Open now")}
                  </Button>
                )}
                {manages && (
                  <>
                    <Button onClick={() => show({ name: "edit" })}>{t("Change")}</Button>
                    <Button onClick={() => show({ name: "new-code" })}>
                      {device.paired_at ? t("Replace the device") : t("Make a new code")}
                    </Button>
                    <Button variant="danger" onClick={() => show({ name: "remove" })}>
                      {t("Remove")}
                    </Button>
                  </>
                )}
              </div>
            }
          />
          <Done message={done} />
          <div className="space-y-10">
            <State device={device} />
            {device.kind === "barrier" && <Openings id={id} />}
            {device.kind !== "barrier" && device.kind !== "camera" && <Noticed id={id} />}
          </div>

          {open?.name === "edit" && (
            <FormDialog
              title={t("Change {name}", { name: device.name })}
              schema={change}
              defaults={{
                name: device.name,
                place: device.place ?? "",
                direction: device.direction ?? "",
                opens_id: device.opens_id ?? "",
              }}
              save={t("Save changes")}
              onClose={close}
              onSave={async (values) => {
                await call(
                  api.PATCH("/connected-devices/{deviceId}", {
                    ...path,
                    body: { ...values, version: device.version },
                  }),
                );
                await finish(t("The changes were saved."));
              }}
            >
              {(form) => <SettingsFields form={form} kind={device.kind} gateId={device.gate_id} />}
            </FormDialog>
          )}
          {open?.name === "new-code" && (
            <ActionDialog
              title={t("Make a new code for {name}?", { name: device.name })}
              confirm={t("Make a code")}
              tone="primary"
              onClose={close}
              onSave={async () => {
                const { data } = await call(
                  api.POST("/connected-devices/{deviceId}/pairing-code", path),
                );
                await finish("", { name: "code", code: data });
              }}
            >
              <p>
                {device.paired_at
                  ? t(
                      "For a new machine, or one that was reset. The present one goes on until the code is used.",
                    )
                  : t("The code from before stops working.")}
              </p>
            </ActionDialog>
          )}
          {open?.name === "code" && (
            <CodeDialog of={device.name} code={open.code} onClose={close} />
          )}
          {open?.name === "open" && (
            <OpenFromAfar
              device={device}
              onClose={close}
              onDone={() => finish(t("The barrier was told to open. See below whether it did."))}
            />
          )}
          {open?.name === "remove" && (
            <ActionDialog
              title={t("Remove {name}?", { name: device.name })}
              confirm={t("Remove device")}
              onClose={close}
              onSave={async () => {
                await call(api.DELETE("/connected-devices/{deviceId}", path));
                await client.invalidateQueries({ queryKey: ["connected-devices"] });
                close();
                router.push("/devices");
              }}
            >
              <p>
                {t(
                  "It stops working here at once, and nothing that it sends is accepted any more. What it recorded stays.{kind}",
                  {
                    kind:
                      device.kind === "barrier" &&
                      t(" Readers that open it send everyone to the guard."),
                  },
                )}
              </p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}

function OpenFromAfar({
  device,
  onClose,
  onDone,
}: {
  device: ConnectedDevice;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  // One dialog opens it once, also when the answer gets lost and somebody presses again.
  const [key] = useState(() => crypto.randomUUID());
  return (
    <ActionDialog
      title={t("Open {name}?", { name: device.name })}
      confirm={t("Open now")}
      tone="primary"
      onClose={onClose}
      onSave={async () => {
        await openBarrier(device.id, key);
        await onDone();
      }}
    >
      <p>
        {t(
          "Do this only when somebody there tells you that the way is clear. It is recorded with your name.",
        )}
      </p>
    </ActionDialog>
  );
}

function State({ device }: { device: ConnectedDevice }) {
  return (
    <div className="space-y-4">
      {device.status === "waiting" && (
        <Notice>
          {t("It is not connected yet. Enter its code in the device within an hour.")}
        </Notice>
      )}
      {device.status === "silent" && (
        <Notice tone="warning">
          {t(
            "Nothing was heard from it since {value}. Check its power and its connection. Until it answers, carry on by hand.",
            { value: atTime(device.last_seen_at!) },
          )}
        </Notice>
      )}
      <Panel className="p-6">
        <Facts
          items={[
            [t("State"), <DeviceState key="state" device={device} />],
            ...(device.fault_since
              ? ([[t("Since"), atTime(device.fault_since)]] as [string, string][])
              : []),
            [t("Last heard"), device.last_seen_at ? atTime(device.last_seen_at) : t("Never")],
            ...(device.direction
              ? ([[t("Direction"), directions[device.direction]]] as [string, string][])
              : []),
            ...(device.opens_name ? ([[t("Opens"), device.opens_name]] as [string, string][]) : []),
            [
              t("Added"),
              t("{added_at} by {added_by}", {
                added_at: formatDate(device.added_at),
                added_by: device.added_by,
              }),
            ],
          ]}
        />
      </Panel>
    </div>
  );
}

function Noticed({ id }: { id: string }) {
  const events = usePages(
    ["device-events", id],
    (cursor) =>
      call(
        api.GET("/connected-devices/{deviceId}/events", {
          params: { path: { deviceId: id }, query: { cursor } },
        }),
      ),
    true,
    () => 15_000,
  );
  return (
    <Section title={t("What it noticed")}>
      <Loaded query={events}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nothing yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("When")}</th>
                    <th scope="col">{t("Who or what")}</th>
                    <th scope="col">{t("What came of it")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((event) => (
                    <tr key={event.id}>
                      <td>{atTime(event.happened_at)}</td>
                      <td data-label={t("Who or what")}>
                        {event.about ??
                          (event.kind === "sensor" ? event.note : null) ??
                          t("Not recognised")}
                        {event.unit && (
                          <span className="text-muted-foreground">, {event.unit}</span>
                        )}
                      </td>
                      <td data-label={t("What came of it")}>{outcomeOf(event)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={events} words={t("Show earlier ones")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function Openings({ id }: { id: string }) {
  const commands = usePages(
    ["device-commands", id],
    (cursor) =>
      call(
        api.GET("/connected-devices/{deviceId}/commands", {
          params: { path: { deviceId: id }, query: { cursor } },
        }),
      ),
    true,
    (rows) => (rows.some((command) => command.status === "waiting") ? 1_000 : 15_000),
  );
  return (
    <Section title={t("When it was told to open")}>
      <Loaded query={commands}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Not yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("When")}</th>
                    <th scope="col">{t("Who or what")}</th>
                    <th scope="col">{t("What came of it")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((command) => (
                    <tr key={command.id}>
                      <td>{atTime(command.asked_at)}</td>
                      <td data-label={t("Who or what")}>
                        {command.requested_by ?? command.reader_name}
                      </td>
                      <td data-label={t("What came of it")}>{openingOf(command)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={commands} words={t("Show earlier ones")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}
