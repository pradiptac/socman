"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, TextArea } from "@/components/forms";
import { Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type BlocklistEntry } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

const entry = z
  .object({
    name: text(120),
    phone: optionalText(30),
    registration: optionalText(20),
    reason: text(500),
  })
  .refine((v) => v.phone || v.registration, {
    path: ["phone"],
    message: "Enter a phone number or a vehicle, so that the gate can recognise them.",
  });

export function Blocklist() {
  const { may, societyId } = useCurrent();
  const path = { params: { path: { societyId } } };
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "remove"; entry: BlocklistEntry }
  >();
  const list = useQuery({
    queryKey: ["blocklist", societyId],
    queryFn: async () => (await call(api.GET("/societies/{societyId}/blocklist", path))).data,
  });
  const changes = may("security.blocklist.manage");
  return (
    <>
      <PageHeader
        title="Not let in"
        intro="The gate refuses these phone numbers and vehicles, also with an invitation. Guards see only that someone is refused, not why."
        action={
          changes && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Add someone
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={list}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nobody is on this list.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Recognised by</th>
                    <th scope="col">Reason</th>
                    <th scope="col">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id}>
                      <td className="font-semibold">{row.name}</td>
                      <td data-label="Recognised by">
                        {[row.phone, row.registration].filter(Boolean).join(", ")}
                      </td>
                      <td data-label="Reason">
                        {row.reason}
                        <p className="text-sm text-muted-foreground">
                          {row.added_by}, {formatDate(row.created_at)}
                        </p>
                      </td>
                      <td className="sm:text-right">
                        {changes && (
                          <Button
                            variant="quiet"
                            onClick={() => show({ name: "remove", entry: row })}
                          >
                            Let in again<span className="sr-only"> {row.name}</span>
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
      {open?.name === "add" && (
        <FormDialog
          title="Stop letting someone in"
          schema={entry}
          defaults={{ name: "", phone: "", registration: "", reason: "" }}
          save="Add to the list"
          tone="danger"
          onClose={close}
          onSave={async (body) => {
            await call(api.POST("/societies/{societyId}/blocklist", { ...path, body }));
            await finish(`${body.name} is no longer let in.`);
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label="Name" />
              <Input form={form} name="phone" type="tel" label="Phone" />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle"
                hint="A phone number, a vehicle, or both. A name alone would also turn away others who share it."
              />
              <TextArea form={form} name="reason" label="Reason" rows={3} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "remove" && (
        <ActionDialog
          title={`Let in ${open.entry.name} again?`}
          confirm="Let in again"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/blocklist/{blocklistEntryId}", {
                params: { path: { blocklistEntryId: open.entry.id } },
              }),
            );
            await finish(`${open.entry.name} is let in again.`);
          }}
        >
          <p>They still need an invitation, or a yes from the household.</p>
        </ActionDialog>
      )}
    </>
  );
}
