"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { useFieldArray } from "react-hook-form";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
  type Form,
} from "@/components/forms";
import {
  Button,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type PurchasingPlace, type Requisition } from "@/lib/api/client";
import { minorUnits, optionalDay, optionalMoney, text } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useOptions, usePlaces } from "./data";
import { Back, BudgetNote, InPlace, OpenOnly, PurchasingTabs, StateBadge } from "./frame";
import { MakeOrder } from "./make-order";
import { AskForPrices, Comparison } from "./quotations";
import { quantity, requestState, requestSteps } from "./words";

/** A quantity as somebody types it, with at most three digits after the point. */
const amountOf = z
  .string()
  .trim()
  .regex(/^\d{1,7}(\.\d{1,3})?$/, "Enter a number, such as 2 or 2.5.")
  .transform(Number)
  .refine((count) => count > 0, "Enter more than zero.");

export function Requests() {
  const { may } = usePlaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InPlace title="Requests">
      {(place) => (
        <>
          <PageHeader
            title="Requests"
            intro="What somebody needs. Purchasing asks for prices and makes the order."
            action={
              may("requisition.create") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  Ask for something
                </Button>
              )
            }
          />
          <RequestList place={place} />
          {open && (
            <NewRequest
              place={place}
              onClose={close}
              onDone={(id) => openNew(`/purchasing/requests/${id}`)}
            />
          )}
        </>
      )}
    </InPlace>
  );
}

function RequestList({ place }: { place: PurchasingPlace }) {
  const [all, setAll] = useState(false);
  const requests = useQuery({
    queryKey: ["purchase-requests", place.book_id, all],
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/purchase-requisitions", {
            params: { path: { bookId: place.book_id }, query: { open: !all || undefined } },
          }),
        )
      ).data,
  });
  return (
    <>
      <OpenOnly all={all} onChange={setAll} words="Show finished requests as well" />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{all ? "Nobody has asked for anything yet." : "No request is open."}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">What</th>
                    <th scope="col">Asked by</th>
                    <th scope="col">Needed by</th>
                    <th scope="col" className="amount">
                      Estimate
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => (
                    <tr key={r.id}>
                      <td>
                        <Link href={`/purchasing/requests/${r.id}`} className="link">
                          {r.title}
                        </Link>{" "}
                        <StateBadge state={requestState(r)} />
                      </td>
                      <td data-label="Asked by">{r.created_by}</td>
                      <td data-label="Needed by">
                        {r.needed_by ? formatDay(r.needed_by) : "No hurry"}
                      </td>
                      <td data-label="Estimate" className="amount">
                        {formatMoney(r.estimate_minor, place.currency)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
    </>
  );
}

const requestForm = (currency: string) =>
  z.object({
    title: text(160),
    reason: text(2000),
    needed_by: optionalDay,
    account_id: z.string().transform((value) => value || null),
    items: z.array(
      z.object({
        part_id: z.string().transform((value) => value || null),
        description: text(200),
        unit: text(20),
        quantity: amountOf,
        estimate_minor: optionalMoney(currency).transform((amount) => amount ?? 0),
      }),
    ),
  });
type RequestFields = z.input<ReturnType<typeof requestForm>>;
const emptyItem = {
  part_id: "",
  description: "",
  unit: "pieces",
  quantity: "1",
  estimate_minor: "",
};

/** `ticketId` ties the request to the maintenance work that it is for. */
export function NewRequest({
  place,
  ticketId = null,
  title = "",
  onClose,
  onDone,
}: {
  place: PurchasingPlace;
  ticketId?: string | null;
  title?: string;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const options = useOptions(place.book_id);
  if (!options.data) return null;
  const { accounts, parts } = options.data;
  return (
    <FormDialog
      title="Ask for something"
      schema={requestForm(place.currency)}
      defaults={{ title, reason: "", needed_by: "", account_id: "", items: [emptyItem] }}
      save="Send to purchasing"
      onClose={onClose}
      onSave={async (values, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/purchase-requisitions", {
            params: { path: { bookId: place.book_id }, header: { "Idempotency-Key": key } },
            body: { ...values, ticket_id: ticketId },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="title" label="What do you need?" hint="Such as: New pump." />
          <TextArea form={form} name="reason" label="Why is it needed?" rows={3} />
          <Items form={form} currency={place.currency} parts={parts} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="needed_by" type="date" label="Needed by (optional)" />
            <Select
              form={form}
              name="account_id"
              label="Paid from the budget for"
              empty="Purchasing decides"
              options={accounts.map((account) => [account.id, account.name])}
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}

function Items({
  form,
  currency,
  parts,
}: {
  form: Form<RequestFields>;
  currency: string;
  parts: { id: string; name: string; unit: string; on_hand: number }[];
}) {
  const { fields, append, remove } = useFieldArray({ control: form.control, name: "items" });
  const total = form
    .watch("items")
    .reduce((sum, item) => sum + (minorUnits(item.estimate_minor, currency) ?? 0), 0);
  return (
    <fieldset className="space-y-3">
      <legend className="font-medium">Things to buy</legend>
      {fields.map((field, i) => (
        <div
          key={field.id}
          role="group"
          aria-label={`Thing ${i + 1}`}
          className="space-y-2 rounded-md bg-muted p-3"
        >
          {parts.length > 0 && (
            <Select
              form={form}
              name={`items.${i}.part_id`}
              label="For the store?"
              hint="Something from the store is added to it when it is delivered."
              empty="No, for something else"
              options={parts.map((part) => [
                part.id,
                `${part.name} (${quantity(part.on_hand, part.unit)} left)`,
              ])}
              onPick={(id) => {
                const part = parts.find((p) => p.id === id);
                if (!part) return;
                form.setValue(`items.${i}.description`, part.name);
                form.setValue(`items.${i}.unit`, part.unit);
              }}
            />
          )}
          <Input form={form} name={`items.${i}.description`} label="What" />
          <div className="grid grid-cols-2 items-end gap-3 sm:grid-cols-3">
            <Input form={form} name={`items.${i}.quantity`} inputMode="decimal" label="How many" />
            <Input form={form} name={`items.${i}.unit`} label="Unit" />
            <Input
              form={form}
              name={`items.${i}.estimate_minor`}
              inputMode="decimal"
              label={`About, in ${currency}`}
            />
          </div>
          {fields.length > 1 && (
            <Button variant="quiet" onClick={() => remove(i)}>
              Remove<span className="sr-only"> thing {i + 1}</span>
            </Button>
          )}
        </div>
      ))}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button onClick={() => append(emptyItem)}>
          <Plus aria-hidden />
          Add another thing
        </Button>
        <p role="status" className="tabular-nums">
          About {formatMoney(total, currency)} in all
        </p>
      </div>
    </fieldset>
  );
}

type Open = { name: "accept" | "decline" | "withdraw" | "ask" | "order" };

export function RequestDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const openNew = useOpenNew();
  const params = { path: { requisitionId: id } };
  const query = useQuery({
    queryKey: ["purchase-request", id],
    queryFn: async () =>
      (await call(api.GET("/purchase-requisitions/{requisitionId}", { params }))).data,
  });
  const { may } = usePlaces(query.data?.book_id);
  return (
    <>
      <PurchasingTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(r) => {
          const decides = r.status === "requested" && may("requisition.decide");
          const buys = r.status === "accepted" && !r.order_id && may("purchase_order.manage");
          const takesBack =
            r.created_by_you && !r.order_id && ["requested", "accepted"].includes(r.status);
          const pricesOpen = !!r.quotations && !r.quotations.opened;
          return (
            <>
              <Back href="/purchasing/requests">All requests</Back>
              <PageHeader
                title={r.title}
                intro={`Request ${r.number}, asked for by ${r.created_by ?? "someone"} on ${formatDateTime(r.created_at)}.`}
                action={
                  <div className="flex flex-wrap gap-3">
                    {takesBack && may("requisition.create") && (
                      <Button onClick={() => show({ name: "withdraw" })}>Take back</Button>
                    )}
                    {(decides || buys) && !r.created_by_you && (
                      <Button onClick={() => show({ name: "decline" })}>Turn down</Button>
                    )}
                    {decides && !r.created_by_you && (
                      <Button variant="primary" onClick={() => show({ name: "accept" })}>
                        Accept
                      </Button>
                    )}
                    {buys && !r.quotations && (
                      <Button onClick={() => show({ name: "ask" })}>Ask vendors for prices</Button>
                    )}
                    {buys && !pricesOpen && (
                      <Button variant="primary" onClick={() => show({ name: "order" })}>
                        Make the order
                      </Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {decides && r.created_by_you && (
                  <Notice>You asked for this, so someone else has to accept it.</Notice>
                )}
                {r.order_id && (
                  <Notice>
                    An order was made.{" "}
                    <Link href={`/purchasing/orders/${r.order_id}`} className="link">
                      Open the order
                    </Link>
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <p className="flex flex-wrap items-center gap-x-4">
                    <span className="text-xl font-semibold tabular-nums">
                      About {formatMoney(r.estimate_minor, r.currency)}
                    </span>
                    <StateBadge state={[requestSteps[r.status], r.status === "requested"]} />
                  </p>
                  <Prose>{r.reason}</Prose>
                  <Facts
                    items={[
                      ["Needed by", r.needed_by ? formatDay(r.needed_by) : "No hurry"],
                      ["Budget", r.account_name ?? "Purchasing decides"],
                      ...(r.decided_by ? [["Decided by", r.decided_by] as [string, string]] : []),
                    ]}
                  />
                  {r.decision_note && <Prose>{r.decision_note}</Prose>}
                  {r.ticket_id && (
                    <p>
                      <Link href={`/maintenance/${r.ticket_id}`} className="link">
                        Maintenance request {r.ticket_number}
                      </Link>
                    </p>
                  )}
                  {r.account_name && r.status === "accepted" && !r.order_id && (
                    <BudgetNote budget={r.budget} account={r.account_name} currency={r.currency} />
                  )}
                </Panel>
                <Wanted request={r} />
                {r.quotations && (
                  <Comparison
                    request={r}
                    comparison={r.quotations}
                    manages={buys}
                    onDone={finish}
                  />
                )}
              </div>
              {open?.name === "accept" && (
                <ActionDialog
                  title="Accept this request?"
                  confirm="Accept"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.POST("/purchase-requisitions/{requisitionId}/approve", { params }),
                    );
                    await finish("Accepted. Next, ask vendors for prices or make the order.");
                  }}
                >
                  <p>
                    This says that it is needed. The order with its price is approved on its own.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title="Turn down this request?"
                  confirm="Turn down"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/purchase-requisitions/{requisitionId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish("The request was turned down.");
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title="Take back this request?"
                  confirm="Take back"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.POST("/purchase-requisitions/{requisitionId}/withdraw", { params }),
                    );
                    await finish("You took the request back.");
                  }}
                >
                  <p>Nothing will be bought. You can ask again later.</p>
                </ActionDialog>
              )}
              {open?.name === "ask" && <AskForPrices request={r} onClose={close} onDone={finish} />}
              {open?.name === "order" && (
                <MakeOrder
                  request={r}
                  onClose={close}
                  onDone={(order) => openNew(`/purchasing/orders/${order}`)}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function Wanted({ request }: { request: Requisition }) {
  return (
    <Section title="Things to buy">
      <Panel>
        <table className="table">
          <thead>
            <tr>
              <th scope="col">What</th>
              <th scope="col">How many</th>
              <th scope="col" className="amount">
                Estimate
              </th>
            </tr>
          </thead>
          <tbody>
            {request.items.map((item) => (
              <tr key={item.id}>
                <td>
                  {item.description}
                  {item.part_id && <p className="text-sm text-muted-foreground">For the store</p>}
                </td>
                <td data-label="How many">{quantity(item.quantity, item.unit)}</td>
                <td data-label="Estimate" className="amount">
                  {formatMoney(item.estimate_minor, request.currency)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>
    </Section>
  );
}
