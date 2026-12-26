"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { FormDialog, Input, TextArea } from "@/components/forms";
import { Button, Empty, Field, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type PurchasingPlace, type Vendor } from "@/lib/api/client";
import { optionalEmail, optionalText, text } from "@/lib/forms";
import { formatMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { usePlaces } from "./data";
import { InPlace, StateBadge } from "./frame";
import { vendorStates } from "./words";

export function Vendors() {
  const { may } = usePlaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InPlace title="Vendors">
      {(place) => (
        <>
          <PageHeader
            title="Vendors"
            intro="Companies and people to buy from. Someone else approves each one before the first order."
            action={
              may("vendor.manage") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  <Plus aria-hidden />
                  Add a vendor
                </Button>
              )
            }
          />
          <VendorList place={place} />
          {open && (
            <VendorForm
              title="Add a vendor"
              onClose={close}
              onSave={async (body) => {
                const { data } = await call(
                  api.POST("/books/{bookId}/vendors", {
                    params: { path: { bookId: place.book_id } },
                    body,
                  }),
                );
                openNew(`/purchasing/vendors/${data.id}`);
              }}
            />
          )}
        </>
      )}
    </InPlace>
  );
}

function VendorList({ place }: { place: PurchasingPlace }) {
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const vendors = useQuery({
    queryKey: ["vendors", place.book_id, search],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/vendors", {
            params: { path: { bookId: place.book_id }, query: { search: search || undefined } },
          }),
        )
      ).data,
  });
  return (
    <>
      <div className="mb-4 max-w-sm">
        <Field label="Find a vendor">
          {(props) => (
            <input
              type="search"
              placeholder="Name or what they supply"
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
              {...props}
            />
          )}
        </Field>
      </div>
      <Loaded query={vendors}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{search ? "No vendor matches." : "There is no vendor yet."}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Vendor</th>
                    <th scope="col">Supplies</th>
                    <th scope="col" className="amount">
                      Still to pay
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((vendor) => (
                    <tr key={vendor.id}>
                      <td>
                        <Link href={`/purchasing/vendors/${vendor.id}`} className="link">
                          {vendor.name}
                        </Link>{" "}
                        {vendor.status !== "approved" && (
                          <StateBadge state={vendorStates[vendor.status]} />
                        )}
                      </td>
                      <td data-label="Supplies">{vendor.supplies}</td>
                      <td data-label="Still to pay" className="amount">
                        {formatMoney(vendor.owed_minor, place.currency)}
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

const vendorForm = z.object({
  name: text(160),
  supplies: text(200),
  tax_number: optionalText(40),
  address: optionalText(500),
  email: optionalEmail,
  phone: optionalText(40),
  note: optionalText(1000),
});

export function VendorForm({
  title,
  vendor,
  onSave,
  onClose,
}: {
  title: string;
  vendor?: Vendor;
  onSave: (body: z.output<typeof vendorForm>) => Promise<unknown>;
  onClose: () => void;
}) {
  return (
    <FormDialog
      title={title}
      schema={vendorForm}
      defaults={{
        name: vendor?.name ?? "",
        supplies: vendor?.supplies ?? "",
        tax_number: vendor?.tax_number ?? "",
        address: vendor?.address ?? "",
        email: vendor?.email ?? "",
        phone: vendor?.phone ?? "",
        note: vendor?.note ?? "",
      }}
      save="Save vendor"
      onClose={onClose}
      onSave={onSave}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label="Name" />
          <Input
            form={form}
            name="supplies"
            label="What they supply"
            hint="Such as: Pumps and valves, with repairs."
          />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="email" type="email" label="Email (optional)" />
            <Input form={form} name="phone" type="tel" label="Phone (optional)" />
          </div>
          <Input form={form} name="tax_number" label="Tax number (optional)" />
          <TextArea form={form} name="address" label="Address (optional)" rows={2} />
          <TextArea
            form={form}
            name="note"
            label="Note (optional)"
            hint="The vendor does not see it."
            rows={2}
          />
        </>
      )}
    </FormDialog>
  );
}
