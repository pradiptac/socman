"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select, type Form } from "@/components/forms";
import { Badge, Button, Dialog, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { useGates } from "@/features/gate/gates";
import { atTime } from "@/features/gate/words";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type ConnectedDevice, type PairingCode } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { deviceKinds, directions, isReader, sendsPeople, stateOf } from "./words";

type Open = { name: "add" } | { name: "code"; of: string; code: PairingCode };

export function useDevices() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["connected-devices", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/connected-devices", { params: { path: { societyId } } }),
        )
      ).data,
    refetchInterval: 30_000,
  });
}

export function DeviceState({ device }: { device: Pick<ConnectedDevice, "status" | "fault"> }) {
  const { words, attention } = stateOf(device);
  return <Badge attention={attention}>{words}</Badge>;
}

export const placeOf = (device: ConnectedDevice) =>
  [device.gate_name, device.place].filter(Boolean).join(", ");

export function Devices() {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const devices = useDevices();
  const manages = may("integrations.device.manage");
  return (
    <>
      <PageHeader
        title="Devices"
        intro="Readers, barriers, attendance machines and cameras, and whether they work. When one fails, people carry on by hand."
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Add a device
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={devices}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {manages
                  ? "No device is connected. Add one to get the code that connects it."
                  : "No device is connected. The office adds them."}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Device</th>
                    <th scope="col">Where</th>
                    <th scope="col">State</th>
                    <th scope="col">Last heard</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((device) => (
                    <tr key={device.id}>
                      <td>
                        <Link href={`/devices/${device.id}`} className="link">
                          {device.name}
                        </Link>
                        <p className="text-sm text-muted-foreground">{deviceKinds[device.kind]}</p>
                      </td>
                      <td data-label="Where">{placeOf(device)}</td>
                      <td data-label="State">
                        <DeviceState device={device} />
                      </td>
                      <td data-label="Last heard">
                        {device.last_seen_at ? atTime(device.last_seen_at) : "Never"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
      {open?.name === "add" && (
        <AddDevice
          onClose={close}
          onDone={(of, code) => finish(`${of} was added.`, { name: "code", of, code })}
        />
      )}
      {open?.name === "code" && (
        <CodeDialog of={open.of} code={open.code} onClose={() => finish(`${open.of} was added.`)} />
      )}
    </>
  );
}

const optionalChoice = z.string().transform((value) => value || null);
const direction = z.enum(["", ...codesOf(directions)]).transform((value) => value || null);

export const settings = {
  name: text(60),
  place: optionalText(80),
  direction,
  opens_id: optionalChoice,
};

const newDevice = z.object({
  ...settings,
  kind: z.enum(codesOf(deviceKinds)),
  gate_id: optionalChoice,
});

type SettingsForm = Form<z.input<z.ZodObject<typeof settings>>>;

/** What a device is called and what it does. Only readers have a direction, and only some open a barrier. */
export function SettingsFields({
  form,
  kind,
  gateId,
}: {
  form: SettingsForm;
  kind: ConnectedDevice["kind"];
  gateId: string | null;
}) {
  const devices = useDevices();
  const barriers = (devices.data ?? []).filter((d) => d.kind === "barrier" && d.gate_id === gateId);
  return (
    <>
      <Input form={form} name="name" label="Name" hint="Such as Main barrier or Entry reader." />
      <Input
        form={form}
        name="place"
        label={gateId ? "Where exactly (optional)" : "Where it is"}
        hint="Such as Left lane or Office."
      />
      {isReader(kind) && (
        <Select
          form={form}
          name="direction"
          label="People who use it are"
          empty="Choose a direction"
          options={choices(directions)}
        />
      )}
      {sendsPeople(kind) && barriers.length > 0 && (
        <Select
          form={form}
          name="opens_id"
          label="Barrier that it opens"
          hint="For a valid pass or card. Everyone else is sent to the guard."
          empty="None. The guard opens"
          options={barriers.map((b) => [b.id, b.name])}
        />
      )}
    </>
  );
}

function AddDevice({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (name: string, code: PairingCode) => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  const gates = useGates();
  return (
    <FormDialog
      title="Add a device"
      schema={newDevice}
      defaults={{
        kind: "code_reader",
        name: "",
        gate_id: "",
        place: "",
        direction: "",
        opens_id: "",
      }}
      save="Add device"
      onClose={onClose}
      onSave={async (values) => {
        const { data } = await call(
          api.POST("/societies/{societyId}/connected-devices", {
            params: { path: { societyId } },
            body: {
              ...values,
              // Chosen for another kind of device, before this one.
              direction: isReader(values.kind) ? values.direction : null,
              opens_id: sendsPeople(values.kind) ? values.opens_id : null,
            },
          }),
        );
        await onDone(values.name, data);
      }}
    >
      {(form) => (
        <>
          <Select form={form} name="kind" label="What it is" options={choices(deviceKinds)} />
          <Select
            form={form}
            name="gate_id"
            label="Gate"
            empty="Not at a gate"
            options={(gates.data ?? [])
              .filter((gate) => gate.status === "active")
              .map((gate) => [gate.id, gate.name])}
            onPick={() => form.setValue("opens_id", "")}
          />
          <SettingsFields
            form={form as unknown as SettingsForm}
            kind={form.watch("kind")}
            gateId={form.watch("gate_id") || null}
          />
        </>
      )}
    </FormDialog>
  );
}

/** Shows the code once. Nobody can look it up later, only make a new one. */
export function CodeDialog({
  of,
  code,
  onClose,
}: {
  of: string;
  code: PairingCode;
  onClose: () => void;
}) {
  return (
    <Dialog title={`Connect ${of}`} onClose={onClose}>
      <div className="space-y-4">
        <p>Enter this code and this address in the device, or in the program beside it.</p>
        <dl className="space-y-3 rounded-md bg-muted px-4 py-3">
          <div>
            <dt className="text-sm text-muted-foreground">Code</dt>
            <dd className="text-3xl font-semibold tracking-wider">{code.code}</dd>
          </div>
          <div>
            <dt className="text-sm text-muted-foreground">Address</dt>
            <dd className="font-medium break-all">{`${window.location.origin}/api/v1`}</dd>
          </div>
        </dl>
        <p>
          The code works once, until {atTime(code.expires_at)}. It is not shown again, but you can
          make a new one at any time.
        </p>
        <Button variant="primary" onClick={onClose}>
          Done
        </Button>
      </div>
    </Dialog>
  );
}
