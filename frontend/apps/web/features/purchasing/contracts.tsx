"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import type { ReactNode } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
} from "@/components/forms";
import { OpenFile } from "@/components/open-file";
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
import {
  api,
  call,
  type PurchasingPlace,
  type VendorContract,
  type VendorContractListItem,
} from "@/lib/api/client";
import { chosen, day, minorUnits, money, optionalText, text, wholeNumber } from "@/lib/forms";
import { formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { BillTable, NewBill } from "./bills";
import { useOptions, usePlaces, useVendorBills } from "./data";
import {
  ApprovalSteps,
  Back,
  BudgetNote,
  Headline,
  InPlace,
  PurchasingTabs,
  StateBadge,
} from "./frame";
import { approvalsFor, contractState } from "./words";

export function VendorContracts() {
  const { may } = usePlaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InPlace title="Contracts">
      {(place) => (
        <>
          <PageHeader
            title="Contracts"
            intro="Agreements that run for a time, such as cleaning or pest control."
            action={
              may("contract.manage") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  <Plus aria-hidden />
                  Add a contract
                </Button>
              )
            }
          />
          <ContractList place={place} />
          {open && (
            <ContractForm
              bookId={place.book_id}
              onClose={close}
              onDone={(id) => openNew(`/purchasing/contracts/${id}`)}
            />
          )}
        </>
      )}
    </InPlace>
  );
}

function ContractList({ place }: { place: PurchasingPlace }) {
  const contracts = useQuery({
    queryKey: ["vendor-contracts", place.book_id],
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/vendor-contracts", {
            params: { path: { bookId: place.book_id } },
          }),
        )
      ).data,
  });
  return (
    <Loaded query={contracts}>
      {(rows) => (
        <ContractTable
          rows={rows}
          currency={place.currency}
          name={(contract) => (
            <Link href={`/purchasing/contracts/${contract.id}`} className="link">
              {contract.title}
            </Link>
          )}
          showVendor
        />
      )}
    </Loaded>
  );
}

export function ContractTable({
  rows,
  currency,
  name,
  showVendor = false,
}: {
  rows: VendorContractListItem[];
  currency: string;
  name: (contract: VendorContractListItem) => ReactNode;
  showVendor?: boolean;
}) {
  return (
    <Panel>
      {rows.length === 0 ? (
        <Empty>There is no contract yet.</Empty>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">Contract</th>
              {showVendor && <th scope="col">Vendor</th>}
              <th scope="col">From and to</th>
              <th scope="col" className="amount">
                Worth
              </th>
              <th scope="col" className="amount">
                Billed
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((contract) => (
              <tr key={contract.id}>
                <td>
                  {name(contract)} <StateBadge state={contractState(contract, today())} />
                </td>
                {showVendor && <td data-label="Vendor">{contract.vendor_name}</td>}
                <td data-label="From and to">
                  {formatDay(contract.starts_on)} to{" "}
                  {formatDay(contract.ended_on ?? contract.ends_on)}
                </td>
                <td data-label="Worth" className="amount">
                  {formatMoney(contract.value_minor, currency)}
                </td>
                <td data-label="Billed" className="amount">
                  {formatMoney(contract.billed_minor, currency)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Panel>
  );
}

/** The time right after a contract, just as long. A year stays a year, apart from leap days. */
function afterwards(from: string, to: string): [string, string] {
  const start = new Date(to);
  start.setUTCDate(start.getUTCDate() + 1);
  const length = Date.parse(to) - Date.parse(from);
  return [start, new Date(start.getTime() + length)].map((d) => d.toISOString().slice(0, 10)) as [
    string,
    string,
  ];
}

function ContractForm({
  bookId,
  renews,
  onClose,
  onDone,
}: {
  bookId: string;
  renews?: VendorContract;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const options = useOptions(bookId);
  const { place } = usePlaces(bookId);
  if (!options.data || !place) return null;
  const { vendors, accounts, resolutions } = options.data;
  const { currency, rules } = place;
  const [starts, ends] = renews ? afterwards(renews.starts_on, renews.ends_on) : ["", ""];
  return (
    <FormDialog
      title={renews ? "Renew this contract" : "Add a contract"}
      schema={z
        .object({
          vendor_id: chosen("Choose a vendor."),
          title: text(160),
          terms: optionalText(5000),
          starts_on: day,
          ends_on: day,
          value_minor: money(currency),
          account_id: chosen("Choose an account."),
          reminder_days: wholeNumber(365),
          resolution_id: z.string().transform((value) => value || null),
        })
        .refine((v) => v.ends_on >= v.starts_on, {
          path: ["ends_on"],
          message: "Choose a day that is not before the first one.",
        })}
      defaults={{
        vendor_id: renews?.vendor_id ?? "",
        title: renews?.title ?? "",
        terms: renews?.terms ?? "",
        starts_on: starts,
        ends_on: ends,
        value_minor: renews ? typedMoney(renews.value_minor, currency) : "",
        account_id: renews?.account_id ?? "",
        reminder_days: String(renews?.reminder_days ?? 60),
        resolution_id: "",
      }}
      save="Send for approval"
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/vendor-contracts", {
            params: { path: { bookId }, header: { "Idempotency-Key": key } },
            body: { ...body, renews_id: renews?.id ?? null },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => {
        const worth = minorUnits(form.watch("value_minor"), currency) ?? 0;
        return (
          <>
            <Select
              form={form}
              name="vendor_id"
              label="Vendor"
              empty="Choose one"
              options={vendors.map((vendor) => [vendor.id, vendor.name])}
            />
            <Input form={form} name="title" label="What it is for" />
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Input form={form} name="starts_on" type="date" label="From" />
              <Input form={form} name="ends_on" type="date" label="To" />
              <Input
                form={form}
                name="value_minor"
                inputMode="decimal"
                label={`Worth in ${currency}`}
              />
              <Input
                form={form}
                name="reminder_days"
                inputMode="numeric"
                label="Days before the end to remind"
              />
            </div>
            <p className="text-sm text-muted-foreground">
              Enter what the whole contract costs. Its bills can never come to more.
            </p>
            <Select
              form={form}
              name="account_id"
              label="Paid from the budget for"
              empty="Choose one"
              options={accounts.map((account) => [account.id, account.name])}
            />
            {approvalsFor(worth, rules) === "resolution" && (
              <Select
                form={form}
                name="resolution_id"
                label="Resolution that allows this"
                empty="Choose one"
                options={resolutions.map((resolution) => [resolution.id, resolution.name])}
              />
            )}
            <TextArea form={form} name="terms" label="What was agreed (optional)" rows={4} />
          </>
        );
      }}
    </FormDialog>
  );
}

type Open = {
  name: "approve" | "decline" | "withdraw" | "end" | "renew" | "file" | "bill";
};

export function VendorContractDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const openNew = useOpenNew();
  const params = { path: { contractId: id } };
  const query = useQuery({
    queryKey: ["vendor-contract", id],
    queryFn: async () => (await call(api.GET("/vendor-contracts/{contractId}", { params }))).data,
  });
  const { may } = usePlaces(query.data?.book_id);
  const manages = may("contract.manage");
  return (
    <>
      <PurchasingTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(contract) => {
          const waiting = contract.status === "waiting";
          const signed = contract.status === "approved";
          const billable =
            (signed || contract.status === "ended") &&
            contract.billed_minor < contract.value_minor &&
            may("bill.record");
          return (
            <>
              <Back href="/purchasing/contracts">All contracts</Back>
              <PageHeader
                title={contract.title}
                intro={`Contract ${contract.number}, entered by ${contract.created_by ?? "someone"}.`}
                action={
                  <div className="flex flex-wrap gap-3">
                    {waiting && manages && (
                      <Button onClick={() => show({ name: "withdraw" })}>Take back</Button>
                    )}
                    {contract.approval.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>Do not approve</Button>
                        <Button variant="primary" onClick={() => show({ name: "approve" })}>
                          Approve
                        </Button>
                      </>
                    )}
                    {signed && manages && contract.ends_on >= today() && (
                      <Button onClick={() => show({ name: "end" })}>End early</Button>
                    )}
                    {billable && (
                      <Button onClick={() => show({ name: "bill" })}>Enter a bill</Button>
                    )}
                    {signed && manages && !contract.renewed_by_id && (
                      <Button onClick={() => show({ name: "renew" })}>Renew</Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {contract.renewed_by_id && (
                  <Notice>
                    This contract was renewed.{" "}
                    <Link href={`/purchasing/contracts/${contract.renewed_by_id}`} className="link">
                      Open the new one
                    </Link>
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <Headline
                    minor={contract.value_minor}
                    currency={contract.currency}
                    state={contractState(contract, today())}
                  >
                    {contract.file_name ? (
                      <OpenFile
                        words="Open the contract"
                        read={() =>
                          call(api.GET("/vendor-contracts/{contractId}/file", { params }))
                        }
                      />
                    ) : (
                      manages && (
                        <Button variant="quiet" onClick={() => show({ name: "file" })}>
                          Add the signed contract
                        </Button>
                      )
                    )}
                  </Headline>
                  {contract.reason && <Prose>{contract.reason}</Prose>}
                  <Facts items={factsOf(contract)} />
                  {contract.terms && <Prose>{contract.terms}</Prose>}
                  {waiting && (
                    <BudgetNote
                      budget={contract.budget}
                      account={contract.account_name}
                      currency={contract.currency}
                    />
                  )}
                </Panel>
                {!waiting && may("vendor.view") && <ContractBills contract={contract} />}
                <ApprovalSteps
                  approval={contract.approval}
                  bookId={contract.book_id}
                  waiting={waiting}
                />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title="Approve this contract?"
                  confirm="Approve"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/vendor-contracts/{contractId}/approve", { params }));
                    await finish("You approved the contract.");
                  }}
                >
                  <p>
                    {formatMoney(contract.value_minor, contract.currency)} to {contract.vendor_name}
                    , until {formatDay(contract.ends_on)}.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title="Do not approve this contract?"
                  confirm="Do not approve"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/vendor-contracts/{contractId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish("The contract was not approved.");
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title="Take back this contract?"
                  confirm="Take back"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/vendor-contracts/{contractId}/withdraw", { params }));
                    await finish("The contract was taken back.");
                  }}
                >
                  <p>Use this when something was entered wrongly. Then enter it again.</p>
                </ActionDialog>
              )}
              {open?.name === "end" && <End contract={contract} onClose={close} onDone={finish} />}
              {open?.name === "renew" && (
                <ContractForm
                  bookId={contract.book_id}
                  renews={contract}
                  onClose={close}
                  onDone={(next) => {
                    close();
                    openNew(`/purchasing/contracts/${next}`);
                  }}
                />
              )}
              {open?.name === "file" && (
                <FileDialog
                  title="Add the signed contract"
                  save="Add file"
                  onClose={close}
                  onSend={async (form) => {
                    await call(
                      api.POST("/vendor-contracts/{contractId}/file", {
                        params,
                        body: { file: "" }, // The form is what is sent.
                        bodySerializer: () => form,
                      }),
                    );
                    await finish("The contract was added. The vendor can open it as well.");
                  }}
                />
              )}
              {open?.name === "bill" && (
                <NewBill
                  bookId={contract.book_id}
                  currency={contract.currency}
                  source={{ kind: "contract", record: contract }}
                  onClose={close}
                  onDone={(bill) => openNew(`/purchasing/bills/${bill}`)}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function factsOf(contract: VendorContract): [string, ReactNode][] {
  const facts: [string, ReactNode][] = [
    [
      "Vendor",
      <Link key="vendor" href={`/purchasing/vendors/${contract.vendor_id}`} className="link">
        {contract.vendor_name}
      </Link>,
    ],
    ["From", formatDay(contract.starts_on)],
    ["To", formatDay(contract.ended_on ?? contract.ends_on)],
    ["Budget", contract.account_name],
    ["Billed so far", formatMoney(contract.billed_minor, contract.currency)],
    ["Reminder", `${contract.reminder_days} days before the end`],
  ];
  if (contract.resolution) facts.push(["Resolution", contract.resolution]);
  if (contract.renews_id) {
    facts.push([
      "Renews",
      <Link key="renews" href={`/purchasing/contracts/${contract.renews_id}`} className="link">
        Contract {contract.renews_number}
      </Link>,
    ]);
  }
  return facts;
}

function ContractBills({ contract }: { contract: VendorContract }) {
  const bills = useVendorBills(contract.book_id, { contract_id: contract.id });
  return (
    <Section title="Bills">
      <Loaded query={bills}>
        {(rows) => (
          <BillTable
            rows={rows}
            currency={contract.currency}
            empty="No bill for this contract yet."
          />
        )}
      </Loaded>
    </Section>
  );
}

function End({
  contract,
  onClose,
  onDone,
}: {
  contract: VendorContract;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  return (
    <FormDialog
      title="End this contract early?"
      schema={z.object({ ended_on: day, reason: text(500) })}
      defaults={{
        ended_on: contract.starts_on > today() ? contract.starts_on : today(),
        reason: "",
      }}
      save="End the contract"
      tone="danger"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/vendor-contracts/{contractId}/end", {
            params: { path: { contractId: contract.id } },
            body,
          }),
        );
        await onDone("The contract was ended.");
      }}
    >
      {(form) => (
        <>
          <p>Work that was done until then can still be billed.</p>
          <Input
            form={form}
            name="ended_on"
            type="date"
            label="Last day"
            min={contract.starts_on}
            max={contract.ends_on}
          />
          <TextArea form={form} name="reason" label="Reason" rows={3} />
        </>
      )}
    </FormDialog>
  );
}
