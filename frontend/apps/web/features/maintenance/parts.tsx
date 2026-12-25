"use client";

import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Dialog, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type SparePart } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { useParts } from "./parts-data";
import { MaintenanceTabs } from "./tabs";
import { count, movementKinds } from "./words";

type Open = { name: "add" } | { name: "edit" | "receive" | "count" | "history"; part: SparePart };

export function Parts() {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const parts = useParts();
  const manages = may("maintenance.part.manage");
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title="Spare parts"
        intro="What is in the store. Parts that are taken for a job are recorded on the page of that job."
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              Add a part
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={parts}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>There are no parts in the list yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Part</th>
                    <th scope="col">In the store</th>
                    <th scope="col">Place</th>
                    <th scope="col">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((part) => {
                    const button = (
                      name: "receive" | "count" | "edit" | "history",
                      words: string,
                    ) => (
                      <Button variant="quiet" onClick={() => show({ name, part })}>
                        {words}
                        <span className="sr-only"> {part.name}</span>
                      </Button>
                    );
                    return (
                      <tr key={part.id}>
                        <td className="font-semibold">
                          {part.name} {part.status === "retired" && <Badge>No longer used</Badge>}
                        </td>
                        <td data-label="In the store">
                          {count(part.on_hand, part.unit)}{" "}
                          {part.status === "active" && part.on_hand < part.minimum && (
                            <Badge attention>Running low</Badge>
                          )}
                        </td>
                        <td data-label="Place">{part.place ?? "Not recorded"}</td>
                        <td>
                          <div className="flex flex-wrap gap-x-4 sm:justify-end">
                            {manages && part.status === "active" && (
                              <>
                                {button("receive", "Add stock")}
                                {button("count", "Correct")}
                              </>
                            )}
                            {manages && button("edit", "Edit")}
                            {button("history", "History")}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
      {(open?.name === "add" || open?.name === "edit") && (
        <PartForm
          part={open.name === "edit" ? open.part : undefined}
          onClose={close}
          onDone={finish}
        />
      )}
      {(open?.name === "receive" || open?.name === "count") && (
        <Move part={open.part} kind={open.name} onClose={close} onDone={finish} />
      )}
      {open?.name === "history" && <Movements part={open.part} onClose={close} />}
    </>
  );
}

const quantity = z
  .string()
  .trim()
  .regex(/^\d{1,7}(\.\d{1,3})?$/, "Enter a number, such as 2 or 1.5.")
  .transform(Number);

const partForm = z.object({
  name: text(120),
  unit: text(20),
  place: optionalText(120),
  minimum: quantity,
  status: z.enum(["active", "retired"]),
});

type Saved = { onClose: () => void; onDone: (message: string) => Promise<unknown> };

function PartForm({ part, onClose, onDone }: Saved & { part?: SparePart }) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={part ? `Edit ${part.name}` : "Add a part"}
      schema={partForm}
      defaults={{
        name: part?.name ?? "",
        unit: part?.unit ?? "pieces",
        place: part?.place ?? "",
        minimum: String(part?.minimum ?? 0),
        status: part?.status ?? "active",
      }}
      save={part ? "Save changes" : "Add part"}
      onClose={onClose}
      onSave={async ({ status, ...body }) => {
        if (part) {
          await call(
            api.PATCH("/spare-parts/{partId}", {
              params: { path: { partId: part.id } },
              body: { ...body, status, version: part.version },
            }),
          );
          return onDone("The changes were saved.");
        }
        await call(
          api.POST("/societies/{societyId}/spare-parts", {
            params: { path: { societyId } },
            body,
          }),
        );
        return onDone(`${body.name} was added. Use “Add stock” for what is in the store.`);
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label="Name" />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="unit"
              label="Counted in"
              hint="Such as pieces, metres or litres."
            />
            <Input
              form={form}
              name="minimum"
              inputMode="decimal"
              label="Smallest stock"
              hint="Below it, you get a message."
            />
          </div>
          <Input form={form} name="place" label="Place (optional)" hint="Such as Shelf 3." />
          {part && (
            <Select
              form={form}
              name="status"
              label="Use"
              options={[
                ["active", "In use"],
                ["retired", "No longer used"],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}

const moveForm = z.object({ quantity, note: optionalText(1000) });

function Move({
  part,
  kind,
  onClose,
  onDone,
}: Saved & { part: SparePart; kind: "receive" | "count" }) {
  const counting = kind === "count";
  return (
    <FormDialog
      title={counting ? `How much ${part.name} is there really?` : `Add stock of ${part.name}`}
      schema={moveForm}
      defaults={{ quantity: "", note: "" }}
      save={counting ? "Correct" : "Add stock"}
      onClose={onClose}
      onSave={async (values, key) => {
        await call(
          api.POST("/spare-parts/{partId}/movements", {
            params: { path: { partId: part.id }, header: { "Idempotency-Key": key } },
            body: { ...values, kind: counting ? "counted" : "received" },
          }),
        );
        await onDone(`The stock of ${part.name} was updated.`);
      }}
    >
      {(form) => (
        <>
          <p>{count(part.on_hand, part.unit)} are recorded.</p>
          <Input
            form={form}
            name="quantity"
            inputMode="decimal"
            label={counting ? `Counted, in ${part.unit}` : `Received, in ${part.unit}`}
          />
          <Input
            form={form}
            name="note"
            label={counting ? "Why it was wrong" : "Note (optional)"}
            hint={counting ? undefined : "Such as the number of the delivery."}
          />
        </>
      )}
    </FormDialog>
  );
}

function Movements({ part, onClose }: { part: SparePart; onClose: () => void }) {
  const { can } = useCurrent();
  const movements = usePages(["part-movements", part.id], (cursor) =>
    call(
      api.GET("/spare-parts/{partId}/movements", {
        params: { path: { partId: part.id }, query: { cursor } },
      }),
    ),
  );
  return (
    <Dialog title={`History of ${part.name}`} onClose={onClose}>
      <Loaded query={movements}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nothing has been recorded yet.</Empty>
            ) : (
              <ul className="divide-y divide-line">
                {rows.map((row) => (
                  <li key={row.id} className="px-4 py-3">
                    <p className="flex flex-wrap justify-between gap-x-4">
                      <span className="font-medium">
                        {movementKinds[row.kind]}
                        {row.ticket_id &&
                          (can("maintenance.ticket.assign") ? (
                            <>
                              {" "}
                              for{" "}
                              <Link href={`/maintenance/${row.ticket_id}`} className="link">
                                job {row.ticket_number}
                              </Link>
                            </>
                          ) : (
                            ` for job ${row.ticket_number}`
                          ))}
                      </span>
                      <span>
                        {row.quantity > 0 && "+"}
                        {count(row.quantity, part.unit)}
                      </span>
                    </p>
                    <p className="text-sm text-muted">
                      {[row.created_by, formatDateTime(row.created_at)].filter(Boolean).join(", ")}
                    </p>
                    {row.note && <p>{row.note}</p>}
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={movements} />
          </Panel>
        )}
      </Loaded>
      <div className="mt-6 flex justify-end">
        <Button onClick={onClose}>Close</Button>
      </div>
    </Dialog>
  );
}
