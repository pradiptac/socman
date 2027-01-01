"use client";

import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Dialog, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type SparePart } from "@/lib/api/client";
import { optionalMoney, optionalText, text } from "@/lib/forms";
import { formatDateTime, formatMoney, typedMoney } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { useParts } from "./parts-data";
import { MaintenanceTabs } from "./tabs";
import { count, movementKinds } from "./words";

type Moving = "receive" | "take" | "count";
type Open = { name: "add" } | { name: "edit" | "history" | Moving; part: SparePart };

export function Parts() {
  const { may } = useCurrent();
  return (
    <>
      <MaintenanceTabs />
      <Store
        title="Spare parts"
        intro="What is in the store. Parts that are taken for a job are recorded on the page of that job."
        noun="part"
        manages={may("maintenance.part.manage")}
      />
    </>
  );
}

/** The store of the society, or that of a club. */
export function Store({
  title,
  intro,
  noun,
  clubId,
  manages,
}: {
  title: string;
  intro: string;
  /** What one thing in it is called. */
  noun: "part" | "thing";
  clubId?: string;
  manages: boolean;
}) {
  const { me } = useCurrent();
  const { currency } = me.context;
  const { open, done, show, close, finish } = useDialogs<Open>();
  const parts = useParts(clubId);
  return (
    <>
      <PageHeader
        title={title}
        intro={intro}
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              Add a {noun}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={parts}>
        {(rows) => (
          <Panel>
            {manages && rows.some((part) => part.value_minor !== null) && (
              <p className="border-b border-border px-4 py-3">
                What is in the store is worth{" "}
                <strong className="tabular-nums">
                  {formatMoney(
                    rows.reduce((sum, part) => sum + (part.value_minor ?? 0), 0),
                    currency,
                  )}
                </strong>
                {unpriced(rows)}. The accounts do not use this.
              </p>
            )}
            {rows.length === 0 ? (
              <Empty>There is nothing in the list yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{clubId ? "What" : "Part"}</th>
                    <th scope="col">In the store</th>
                    <th scope="col">Place</th>
                    {manages && (
                      <th scope="col" className="amount">
                        Worth
                      </th>
                    )}
                    <th scope="col">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((part) => {
                    const button = (name: Moving | "edit" | "history", words: string) => (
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
                        {manages && (
                          <td data-label="Worth" className="amount">
                            {part.value_minor === null
                              ? "No price"
                              : formatMoney(part.value_minor, currency)}
                          </td>
                        )}
                        <td>
                          <div className="flex flex-wrap gap-x-4 sm:justify-end">
                            {manages && part.status === "active" && (
                              <>
                                {button("receive", "Add stock")}
                                {clubId && button("take", "Take out")}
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
          noun={noun}
          clubId={clubId}
          onClose={close}
          onDone={finish}
        />
      )}
      {(open?.name === "receive" || open?.name === "take" || open?.name === "count") && (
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

/** How many things are in the store without a price, because the sum leaves them out. */
function unpriced(rows: SparePart[]) {
  const count = rows.filter((part) => part.on_hand > 0 && part.price_minor === null).length;
  if (count === 0) return "";
  return count === 1 ? ", without 1 that has no price" : `, without ${count} that have no price`;
}

const partForm = (currency: string) =>
  z.object({
    price_minor: optionalMoney(currency).refine(
      (minor) => minor !== 0,
      "Enter more than zero, or leave it empty.",
    ),
    name: text(120),
    unit: text(20),
    place: optionalText(120),
    minimum: quantity,
    status: z.enum(["active", "retired"]),
  });

type Saved = { onClose: () => void; onDone: (message: string) => Promise<unknown> };

function PartForm({
  part,
  noun,
  clubId,
  onClose,
  onDone,
}: Saved & { part?: SparePart; noun: string; clubId?: string }) {
  const { societyId, me } = useCurrent();
  const { currency } = me.context;
  return (
    <FormDialog
      title={part ? `Edit ${part.name}` : `Add a ${noun}`}
      schema={partForm(currency)}
      defaults={{
        name: part?.name ?? "",
        unit: part?.unit ?? "pieces",
        place: part?.place ?? "",
        minimum: String(part?.minimum ?? 0),
        price_minor: part?.price_minor ? typedMoney(part.price_minor, currency) : "",
        status: part?.status ?? "active",
      }}
      save={part ? "Save changes" : `Add ${noun}`}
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
          clubId
            ? api.POST("/clubs/{clubId}/spare-parts", { params: { path: { clubId } }, body })
            : api.POST("/societies/{societyId}/spare-parts", {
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
          <Input
            form={form}
            name="price_minor"
            inputMode="decimal"
            label={`Price of one in ${currency} (optional)`}
            hint="It shows what the store is worth. The accounts do not use it."
          />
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

const moving = {
  receive: {
    title: (name: string) => `Add stock of ${name}`,
    amount: "Received",
    hint: "Such as the number of the delivery.",
    save: "Add stock",
    sent: "received",
  },
  take: {
    title: (name: string) => `Take out ${name}`,
    amount: "Used",
    hint: "Such as what it was for.",
    save: "Take out",
    sent: "taken",
  },
  count: {
    title: (name: string) => `How much ${name} is there really?`,
    amount: "Counted",
    hint: undefined,
    save: "Correct",
    sent: "counted",
  },
} as const;

const moveForm = z.object({ quantity, note: optionalText(1000) });

function Move({ part, kind, onClose, onDone }: Saved & { part: SparePart; kind: Moving }) {
  const words = moving[kind];
  return (
    <FormDialog
      title={words.title(part.name)}
      schema={moveForm}
      defaults={{ quantity: "", note: "" }}
      save={words.save}
      onClose={onClose}
      onSave={async (values, key) => {
        await call(
          api.POST("/spare-parts/{partId}/movements", {
            params: { path: { partId: part.id }, header: { "Idempotency-Key": key } },
            body: { ...values, kind: words.sent },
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
            label={`${words.amount}, in ${part.unit}`}
          />
          <Input
            form={form}
            name="note"
            label={kind === "count" ? "Why it was wrong" : "Note (optional)"}
            hint={words.hint}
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
              <ul className="divide-y divide-border">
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
                    <p className="text-sm text-muted-foreground">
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
