"use client";

import { Plus } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, type Form } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { useBuildings } from "@/features/property/use-buildings";
import { api, call, type Gate, type GateDevice, type Shift } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { newDeviceKey, readServerKey } from "./offline/seal";
import { forgetDevice, readDevice, saveDevice } from "./offline/store";
import { Poster } from "./poster";
import { atTime } from "./words";

type Open =
  | { name: "add" }
  | { name: "edit" | "close" | "open" | "register" | "code" | "uncode"; gate: Gate }
  | { name: "withdraw"; device: GateDevice }
  | { name: "end"; shift: Shift };

const named = z.object({ name: text(80) });
const placed = named.extend({ building_id: z.string().transform((id) => id || null) });

export function useGates(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["gates", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/gates", { params: { path: { societyId } } })))
        .data,
    enabled,
  });
}

export function Gates() {
  const { can, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const gates = useGates();
  // The code is told once, so it waits here until somebody has printed it.
  const [poster, setPoster] = useState<{ gate: Gate; token: string }>();
  const manages = may("security.gate.manage");
  const prepares = may("security.device.manage");
  if (poster) return <Poster {...poster} onBack={() => setPoster(undefined)} />;
  return (
    <>
      <PageHeader
        title={t("Gates")}
        intro={t(
          "Where guards work, who is on shift, and which devices can go on without a connection.",
        )}
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a gate")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <div className="space-y-10">
        <Loaded query={gates}>
          {(rows) => (
            <Panel>
              {rows.length === 0 ? (
                <Empty>{t("There is no gate yet. Guards need one to start a shift.")}</Empty>
              ) : (
                <ul className="divide-y divide-border">
                  {rows.map((gate) => (
                    <li
                      key={gate.id}
                      className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                    >
                      <p className="text-xl font-semibold">
                        {gate.name} {gate.status === "closed" && <Badge>{t("Closed")}</Badge>}
                        {gate.building_name && (
                          <span className="block text-sm font-normal text-muted-foreground">
                            {t("Desk of {building_name}", { building_name: gate.building_name })}
                          </span>
                        )}
                        {gate.visitors_ask && (
                          <span className="block text-sm font-normal text-muted-foreground">
                            {t("Visitors can scan a code here and ask the home by themselves")}
                          </span>
                        )}
                      </p>
                      <div className="flex flex-wrap gap-x-4">
                        {prepares && gate.status === "active" && !gate.building_id && (
                          <Button variant="quiet" onClick={() => show({ name: "register", gate })}>
                            {t("Use this device here")}
                            <span className="sr-only"> {t("at {name}", { name: gate.name })}</span>
                          </Button>
                        )}
                        {manages && (
                          <>
                            {gate.status === "active" && !gate.building_id && (
                              <Button variant="quiet" onClick={() => show({ name: "code", gate })}>
                                {gate.visitors_ask
                                  ? t("New code for visitors")
                                  : t("Code for visitors")}
                                <span className="sr-only">
                                  {" "}
                                  {t("at {name}", { name: gate.name })}
                                </span>
                              </Button>
                            )}
                            {gate.visitors_ask && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "uncode", gate })}
                              >
                                {t("Turn the code off")}
                                <span className="sr-only">
                                  {" "}
                                  {t("at {name}", { name: gate.name })}
                                </span>
                              </Button>
                            )}
                            <Button variant="quiet" onClick={() => show({ name: "edit", gate })}>
                              {t("Change")}
                              <span className="sr-only"> {gate.name}</span>
                            </Button>
                            <Button
                              variant="quiet"
                              onClick={() =>
                                show({ name: gate.status === "active" ? "close" : "open", gate })
                              }
                            >
                              {gate.status === "active" ? t("Close") : t("Open again")}
                              <span className="sr-only"> {gate.name}</span>
                            </Button>
                          </>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </Panel>
          )}
        </Loaded>
        {can("security.shift.view") && <Shifts onEnd={(shift) => show({ name: "end", shift })} />}
        {can("security.device.manage") && (
          <Devices onWithdraw={(device) => show({ name: "withdraw", device })} />
        )}
      </div>

      {open?.name === "add" && (
        <FormDialog
          title={t("Add a gate")}
          schema={placed}
          defaults={{ name: "", building_id: "" }}
          save={t("Add gate")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/societies/{societyId}/gates", { params: { path: { societyId } }, body }),
            );
            await finish(
              t("{name} was added. Give guards the role for it under “People”.", {
                name: body.name,
              }),
            );
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} hint={t("Such as Main gate.")} />
              <BuildingChoice form={form} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "edit" && (
        <FormDialog
          title={t("Change {name}", { name: open.gate.name })}
          schema={placed}
          defaults={{ name: open.gate.name, building_id: open.gate.building_id ?? "" }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            await change(open.gate, values);
            await finish(t("Changes saved."));
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} />
              <BuildingChoice form={form} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "code" && (
        <ActionDialog
          title={t("Make a code for visitors at {name}?", { name: open.gate.name })}
          confirm={t("Make the code")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            const { data } = await call(
              api.POST("/gates/{gateId}/ask-code", {
                params: { path: { gateId: open.gate.id } },
              }),
            );
            setPoster({ gate: open.gate, token: data.token });
            await finish("");
          }}
        >
          <p>
            {t(
              "You print it and put it up at the gate. Visitors scan it with their phone, enter their name and the number of the home, and the home is asked. The home has to agree, and the guard still decides who comes in.",
            )}
          </p>
          {open.gate.visitors_ask && (
            <p className="mt-3 font-medium">{t("The code that hangs there now stops working.")}</p>
          )}
        </ActionDialog>
      )}
      {open?.name === "uncode" && (
        <ActionDialog
          title={t("Turn off the code at {name}?", { name: open.gate.name })}
          confirm={t("Turn it off")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/gates/{gateId}/ask-code", {
                params: { path: { gateId: open.gate.id } },
              }),
            );
            await finish(t("The code no longer works. Take the printed one down."));
          }}
        >
          <p>{t("Visitors then ask the guard again, who asks the home.")}</p>
        </ActionDialog>
      )}
      {open?.name === "close" && (
        <ActionDialog
          title={t("Close {name}?", { name: open.gate.name })}
          confirm={t("Close gate")}
          onClose={close}
          onSave={async () => {
            await change(open.gate, { status: "closed" });
            await finish(t("{name} is closed.", { name: open.gate.name }));
          }}
        >
          <p>
            {t("Nobody can start a shift there until it is open again. What was recorded stays.")}
          </p>
        </ActionDialog>
      )}
      {open?.name === "open" && (
        <ActionDialog
          title={t("Open {name} again?", { name: open.gate.name })}
          confirm={t("Open gate")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await change(open.gate, { status: "active" });
            await finish(t("{name} is open again.", { name: open.gate.name }));
          }}
        >
          <p>{t("Guards of this gate can start their shifts there.")}</p>
        </ActionDialog>
      )}
      {open?.name === "register" && (
        <Register
          gate={open.gate}
          onClose={close}
          onDone={() =>
            finish(
              t(
                "This device now belongs to {name}. It is ready to work without a connection as soon as a guard starts a shift on it.",
                { name: open.gate.name },
              ),
            )
          }
        />
      )}
      {open?.name === "withdraw" && (
        <ActionDialog
          title={t("Withdraw {name}?", { name: open.device.name })}
          confirm={t("Withdraw device")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/gate-devices/{deviceId}", {
                params: { path: { deviceId: open.device.id } },
              }),
            );
            if ((await readDevice())?.id === open.device.id) await forgetDevice();
            await finish(t("{name} was withdrawn.", { name: open.device.name }));
          }}
        >
          <p>
            {t(
              "It gets no more passes, and what it recorded without a connection and has not sent is no longer accepted. If it was lost, also end the sign-in of whoever used it.",
            )}
          </p>
        </ActionDialog>
      )}
      {open?.name === "end" && (
        <ActionDialog
          title={t("End the shift of {guard_name}?", { guard_name: open.shift.guard_name })}
          confirm={t("End shift")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/shifts/{shiftId}/end", { params: { path: { shiftId: open.shift.id } } }),
            );
            await finish(
              t("The shift of {guard_name} was ended.", { guard_name: open.shift.guard_name }),
            );
          }}
        >
          <p>{t("For a guard who left without doing so. They can start a new one at any time.")}</p>
        </ActionDialog>
      )}
    </>
  );
}

/** A desk at the door of a building checks a second time. Nobody comes in there. */
function BuildingChoice({ form }: { form: Form<z.input<typeof placed>> }) {
  const buildings = useBuildings();
  // The browser would drop the chosen building if it were not among the choices yet.
  if (!buildings.data) return null;
  return (
    <Select
      form={form}
      name="building_id"
      label={t("Where it is")}
      hint={t("At the desk of a building, guards check again who came in at a gate.")}
      empty={t("At the edge of the society")}
      options={buildings.data.map((building) => [
        building.id,
        t("Desk of {name}", { name: building.name }),
      ])}
    />
  );
}

const change = ({ id, name, status, version, building_id }: Gate, to: Partial<Gate>) =>
  call(
    api.PATCH("/gates/{gateId}", {
      params: { path: { gateId: id } },
      body: { name, status, version, building_id, ...to },
    }),
  );

function Register({
  gate,
  onClose,
  onDone,
}: {
  gate: Gate;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const client = useQueryClient();
  const now = useThisDevice();
  if (now.data === undefined) return null;
  return (
    <FormDialog
      title={t("Use this device at {name}", { name: gate.name })}
      schema={named}
      defaults={{ name: "" }}
      save={t("Use this device")}
      onClose={onClose}
      onSave={async ({ name }) => {
        // The private half stays in this browser. Nobody can read it, and no copy exists.
        const { pair, publicKey } = await newDeviceKey();
        const { data } = await call(
          api.POST("/gates/{gateId}/devices", {
            params: { path: { gateId: gate.id } },
            body: { name, public_key: publicKey },
          }),
        );
        await forgetDevice();
        await saveDevice({
          id: data.id,
          name,
          gateId: gate.id,
          gateName: gate.name,
          pair,
          serverKey: await readServerKey(data.server_key),
        });
        await client.invalidateQueries({ queryKey: ["this-device"] });
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Do this only on a device that stays at the gate. During a shift it keeps the passes of the day, encrypted, so that guards can go on when the connection fails.",
            )}
          </p>
          {now.data && (
            <p className="font-medium">
              {t(
                "Until now this device belonged to {gateName}. Entries that it has not sent yet are lost.",
                { gateName: now.data.gateName },
              )}
            </p>
          )}
          <Input
            form={form}
            name="name"
            label={t("Name of the device")}
            hint={t("Such as Tablet 1.")}
          />
        </>
      )}
    </FormDialog>
  );
}

const useThisDevice = () =>
  useQuery({
    queryKey: ["this-device"],
    // Some browsers keep nothing in private windows.
    queryFn: async () => (await readDevice().catch(() => undefined)) ?? null,
    networkMode: "always",
  });

function Devices({ onWithdraw }: { onWithdraw: (device: GateDevice) => void }) {
  const { may, societyId } = useCurrent();
  const here = useThisDevice();
  const devices = useQuery({
    queryKey: ["gate-devices", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/gate-devices", { params: { path: { societyId } } }),
        )
      ).data,
  });
  return (
    <Section title={t("Devices that can work without a connection")}>
      <Loaded query={devices}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t(
                  "No device is prepared. Open this page on the device that stays at the gate, and choose “Use this device here”.",
                )}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Device")}</th>
                    <th scope="col">{t("Gate")}</th>
                    <th scope="col">{t("Last used")}</th>
                    <th scope="col">
                      <span className="sr-only">{t("Actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((device) => (
                    <tr key={device.id}>
                      <td>
                        <span className="font-semibold">{device.name}</span>{" "}
                        {here.data?.id === device.id && <Badge>{t("This device")}</Badge>}
                        <p className="text-sm text-muted-foreground">
                          {t("Prepared by {registered_by}, {registered_at}", {
                            registered_by: device.registered_by,
                            registered_at: formatDate(device.registered_at),
                          })}
                        </p>
                      </td>
                      <td data-label={t("Gate")}>{device.gate_name}</td>
                      <td data-label={t("Last used")}>
                        {device.last_seen_at ? atTime(device.last_seen_at) : t("Not yet")}
                      </td>
                      <td className="sm:text-right">
                        {may("security.device.manage") && (
                          <Button variant="quiet" onClick={() => onWithdraw(device)}>
                            {t("Withdraw")}
                            <span className="sr-only"> {device.name}</span>
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function Shifts({ onEnd }: { onEnd: (shift: Shift) => void }) {
  const { may, societyId } = useCurrent();
  const shifts = usePages(["shifts", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/shifts", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <Section title={t("Shifts")}>
      <Loaded query={shifts}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nobody has worked at a gate yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Guard")}</th>
                    <th scope="col">{t("Gate")}</th>
                    <th scope="col">{t("Started")}</th>
                    <th scope="col">{t("Ended")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((shift) => (
                    <tr key={shift.id}>
                      <td>
                        <span className="font-semibold">{shift.guard_name}</span>
                        {shift.handover_note && (
                          <p className="text-sm whitespace-pre-line text-muted-foreground">
                            {shift.handover_note}
                          </p>
                        )}
                      </td>
                      <td data-label={t("Gate")}>{shift.gate_name}</td>
                      <td data-label={t("Started")}>{atTime(shift.started_at)}</td>
                      <td data-label={t("Ended")}>
                        {shift.ended_at ? (
                          atTime(shift.ended_at)
                        ) : (
                          <span className="flex flex-wrap items-center gap-x-3">
                            <Badge attention>{t("On shift now")}</Badge>
                            {may("security.shift.manage") && (
                              <Button variant="quiet" onClick={() => onEnd(shift)}>
                                {t("End")}
                                <span className="sr-only">
                                  {" "}
                                  {t("the shift of {guard_name}", { guard_name: shift.guard_name })}
                                </span>
                              </Button>
                            )}
                          </span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={shifts} words={t("Show earlier shifts")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}
