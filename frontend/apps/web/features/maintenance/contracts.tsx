"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type ServiceContract } from "@/lib/api/client";
import { day, optionalText, text } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { AssetsField, type ChosenAsset } from "./asset-field";
import { MaintenanceTabs } from "./tabs";
import { contractKinds, daysUntil } from "./words";

export function Contracts() {
  const { may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "edit"; contract: ServiceContract }
  >();
  const contracts = useQuery({
    queryKey: ["contracts", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/service-contracts", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const manages = may("maintenance.contract.manage");
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={t("Contracts")}
        intro={t("Service contracts and warranties. You get a message 30 days before one ends.")}
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a contract")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={contracts}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There is no contract yet.")}</Empty>
            ) : (
              <ContractList
                rows={rows}
                onEdit={manages ? (contract) => show({ name: "edit", contract }) : undefined}
              />
            )}
          </Panel>
        )}
      </Loaded>
      {open && (
        <ContractForm
          contract={open.name === "edit" ? open.contract : undefined}
          onClose={close}
          onDone={finish}
        />
      )}
    </>
  );
}

function Ending({ on }: { on: string }) {
  const left = daysUntil(on, today());
  if (left < 0) return <Badge>{t("Ended")}</Badge>;
  if (left <= 30) return <Badge attention>{t("Ends soon")}</Badge>;
  return null;
}

export function ContractList({
  rows,
  onEdit,
}: {
  rows: ServiceContract[];
  onEdit?: (contract: ServiceContract) => void;
}) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((contract) => (
        <li key={contract.id} className="px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-x-6">
            <p className="flex flex-wrap items-center gap-x-3">
              <span className="font-semibold">{contract.provider}</span>
              <Ending on={contract.ends_on} />
            </p>
            {onEdit && (
              <Button variant="quiet" onClick={() => onEdit(contract)}>
                {t("Edit")}
                <span className="sr-only"> {contract.provider}</span>
              </Button>
            )}
          </div>
          <p className="text-sm text-muted-foreground">
            {[
              contractKinds[contract.kind],
              t("{starts_on} to {ends_on}", {
                starts_on: formatDay(contract.starts_on),
                ends_on: formatDay(contract.ends_on),
              }),
              contract.reference && t("number {reference}", { reference: contract.reference }),
            ]
              .filter(Boolean)
              .join(", ")}
          </p>
          {contract.phone && (
            <p>
              {tx(
                "Phone <1>{phone}</1>",
                { phone: contract.phone },
                {
                  1: (inner) => (
                    <a href={`tel:${contract.phone?.replace(/[^\d+]/g, "")}`} className="link">
                      {inner}
                    </a>
                  ),
                },
              )}
            </p>
          )}
          {contract.note && <p className="max-w-prose">{contract.note}</p>}
          {onEdit && contract.assets.length > 0 && (
            <p className="flex flex-wrap gap-x-3">
              <span className="text-muted-foreground">{t("Covers")}</span>
              {contract.assets.map((asset) => (
                <Link key={asset.id} href={`/equipment/${asset.id}`} className="link">
                  {asset.name}
                </Link>
              ))}
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}

const contractForm = z
  .object({
    kind: z.enum(codesOf(contractKinds)),
    provider: text(120),
    phone: optionalText(40),
    reference: optionalText(80),
    starts_on: day,
    ends_on: day,
    note: optionalText(1000),
  })
  .refine((values) => values.ends_on >= values.starts_on, {
    path: ["ends_on"],
    error: () => t("Choose an end after the start."),
  });

function ContractForm({
  contract,
  onClose,
  onDone,
}: {
  contract?: ServiceContract;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  const [assets, setAssets] = useState<ChosenAsset[]>(contract?.assets ?? []);
  return (
    <FormDialog
      title={
        contract
          ? t("Edit the contract with {provider}", { provider: contract.provider })
          : t("Add a contract")
      }
      schema={contractForm}
      defaults={{
        kind: contract?.kind ?? "maintenance",
        provider: contract?.provider ?? "",
        phone: contract?.phone ?? "",
        reference: contract?.reference ?? "",
        starts_on: contract?.starts_on ?? "",
        ends_on: contract?.ends_on ?? "",
        note: contract?.note ?? "",
      }}
      save={contract ? t("Save changes") : t("Add contract")}
      onClose={onClose}
      onSave={async (values, key) => {
        const body = { ...values, asset_ids: assets.map((asset) => asset.id) };
        if (contract) {
          await call(
            api.PATCH("/service-contracts/{contractId}", {
              params: { path: { contractId: contract.id } },
              body: { ...body, version: contract.version },
            }),
          );
          return onDone(t("The changes were saved."));
        }
        await call(
          api.POST("/societies/{societyId}/service-contracts", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        return onDone(t("The contract with {provider} was added.", { provider: values.provider }));
      }}
    >
      {(form) => (
        <>
          <Select form={form} name="kind" label={t("Kind")} options={choices(contractKinds)} />
          <Input form={form} name="provider" label={t("Company")} />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="starts_on" type="date" label={t("From")} />
            <Input form={form} name="ends_on" type="date" label={t("Last day")} />
            <Input form={form} name="phone" type="tel" label={t("Phone (optional)")} />
            <Input form={form} name="reference" label={t("Contract number (optional)")} />
          </div>
          <AssetsField value={assets} onChange={setAssets} />
          <TextArea
            form={form}
            name="note"
            label={t("What is agreed (optional)")}
            hint={t("Such as: Four visits a year.")}
            rows={3}
          />
        </>
      )}
    </FormDialog>
  );
}
