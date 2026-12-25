"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState, type ReactNode } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, ReasonDialog, type Form } from "@/components/forms";
import {
  Badge,
  Button,
  Dialog,
  DialogActions,
  Empty,
  Field,
  FormError,
  Loaded,
  Panel,
  Section,
} from "@/components/ui";
import { PeopleField, PersonField, type Person } from "@/features/residents/person-search";
import { api, call, errorMessage, type Ownership, type Unit } from "@/lib/api/client";
import { chosen, day, optionalDay, share } from "@/lib/forms";
import { formatPeriod, formatShare, phase, today } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { verifications } from "./words";

type Open =
  | { name: "add" | "transfer" }
  | { name: "verify" | "reject" | "end" | "attach"; ownership: Ownership };

/** A resident sees today's owners. Staff also see earlier, later and rejected entries. */
export function Owners({ unit }: { unit: Unit }) {
  const { may, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const all = useQuery({
    queryKey: ["ownerships", unit.id],
    queryFn: async () =>
      (await call(api.GET("/units/{unitId}/ownerships", { params: { path: { unitId: unit.id } } })))
        .data,
    enabled: unit.history_visible,
  });
  const query = unit.history_visible ? all : { ...all, data: unit.ownerships, error: null };
  const mayManage = may("property.unit.manage");
  const mayVerify = may("property.ownership.verify");

  const actions = (o: Ownership): ReactNode => {
    const live = o.verification_status !== "rejected" && phase(o) !== "past";
    const pending = o.verification_status === "pending";
    const button = (words: string, link: string, onClick: () => void) => (
      <Button key={words} variant="quiet" onClick={onClick}>
        {words}
        <span className="sr-only">{` ${link} ${o.display_name}`}</span>
      </Button>
    );
    return (
      <div className="flex flex-wrap gap-x-4 sm:justify-end">
        {pending && mayVerify && button("Verify", "", () => show({ name: "verify", ownership: o }))}
        {pending &&
          mayManage &&
          button(o.proof_file_name ? "Replace proof" : "Attach proof", "for", () =>
            show({ name: "attach", ownership: o }),
          )}
        {o.proof_file_name && can("property.ownership.verify") && <OpenProof ownership={o} />}
        {live &&
          !pending &&
          mayManage &&
          button("End", "ownership of", () => show({ name: "end", ownership: o }))}
        {o.verification_status !== "rejected" &&
          mayVerify &&
          button("Reject", "", () => show({ name: "reject", ownership: o }))}
      </div>
    );
  };

  return (
    <Section
      title="Owners"
      action={
        mayManage &&
        unit.status === "active" && (
          <>
            <Button onClick={() => show({ name: "add" })}>Add owner</Button>
            <Button onClick={() => show({ name: "transfer" })}>Transfer ownership</Button>
          </>
        )
      }
    >
      <Done message={done} />
      <Loaded query={query}>
        {(rows) => {
          const past = (o: Ownership) =>
            o.verification_status === "rejected" || phase(o) === "past";
          const live = rows.filter((o) => !past(o));
          const earlier = rows.filter(past);
          return (
            <>
              <Panel>
                {live.length === 0 ? (
                  <Empty>No owner is recorded.</Empty>
                ) : (
                  <OwnerTable rows={live} actions={unit.history_visible ? actions : undefined} />
                )}
              </Panel>
              {earlier.length > 0 && (
                <details className="mt-3">
                  <summary className="cursor-pointer py-2 font-medium text-accent">
                    Earlier owners and rejected entries ({earlier.length})
                  </summary>
                  <Panel>
                    <OwnerTable rows={earlier} actions={actions} />
                  </Panel>
                </details>
              )}
            </>
          );
        }}
      </Loaded>

      {open?.name === "add" && <AddOwner unit={unit} onClose={close} onDone={finish} />}
      {open?.name === "transfer" && <Transfer unit={unit} onClose={close} onDone={finish} />}
      {open?.name === "attach" && (
        <AttachProof
          ownership={open.ownership}
          onClose={close}
          onDone={() => finish("The proof was attached.")}
        />
      )}
      {open?.name === "verify" && (
        <ActionDialog
          title={`Verify ${open.ownership.display_name} as owner?`}
          confirm="Verify owner"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/ownerships/{ownershipId}/verify", {
                params: { path: { ownershipId: open.ownership.id } },
              }),
            );
            await finish(`${open.ownership.display_name} is a verified owner of ${unit.code}.`);
          }}
        >
          <p>
            You confirm that you compared this entry with a document such as the sale deed or the
            share certificate.
            {!open.ownership.proof_file_name && " No proof is attached."}
          </p>
        </ActionDialog>
      )}
      {open?.name === "reject" && (
        <ReasonDialog
          title={`Reject this entry for ${open.ownership.display_name}?`}
          confirm="Reject entry"
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/ownerships/{ownershipId}/reject", {
                params: { path: { ownershipId: open.ownership.id } },
                body: { reason },
              }),
            );
            await finish("The entry was rejected. It stays in the history of the unit.");
          }}
        >
          <p>
            Use this for a mistake. When an owner sold the unit, transfer the ownership or end it
            instead.
          </p>
        </ReasonDialog>
      )}
      {open?.name === "end" && (
        <FormDialog
          title={`End the ownership of ${open.ownership.display_name}?`}
          schema={endForm}
          defaults={{ valid_until: today() }}
          save="End ownership"
          tone="danger"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/ownerships/{ownershipId}/end", {
                params: { path: { ownershipId: open.ownership.id } },
                body,
              }),
            );
            await finish(`The ownership of ${open.ownership.display_name} has an end date.`);
          }}
        >
          {(form) => (
            <Input
              form={form}
              name="valid_until"
              type="date"
              label="No longer owner from"
              hint="They lose access to the unit on this day. An end cannot be postponed later."
            />
          )}
        </FormDialog>
      )}
    </Section>
  );
}

function OwnerTable({
  rows,
  actions,
}: {
  rows: Ownership[];
  actions?: (ownership: Ownership) => ReactNode;
}) {
  const { can } = useCurrent();
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">Owner</th>
          <th scope="col">Share</th>
          <th scope="col">Period</th>
          {actions && (
            <th scope="col">
              <span className="sr-only">Actions</span>
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {rows.map((o) => (
          <tr key={o.id}>
            <td>
              {can("resident.profile.view") ? (
                <Link href={`/residents/${o.resident_id}`} className="link">
                  {o.display_name}
                </Link>
              ) : (
                <span className="font-semibold">{o.display_name}</span>
              )}
              {o.verification_status !== "verified" && (
                <p className="mt-1">
                  <Badge attention={o.verification_status === "pending"}>
                    {verifications[o.verification_status]}
                  </Badge>
                </p>
              )}
              {o.rejected_reason && <p className="text-sm text-muted">{o.rejected_reason}</p>}
            </td>
            <td data-label="Share">
              {o.share_basis_points === null ? "Not recorded" : formatShare(o.share_basis_points)}
            </td>
            <td data-label="Period">
              {formatPeriod(o)}
              {phase(o) === "upcoming" && " (not started)"}
            </td>
            {actions && <td>{actions(o)}</td>}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** The link works for a minute, so it is made when someone asks for it. */
function OpenProof({ ownership }: { ownership: Ownership }) {
  const open = useMutation({
    mutationFn: async () =>
      (
        await call(
          api.GET("/ownerships/{ownershipId}/proof", {
            params: { path: { ownershipId: ownership.id } },
          }),
        )
      ).data,
    onSuccess: ({ url }) => window.location.assign(url),
  });
  return (
    <>
      <Button variant="quiet" busy={open.isPending} onClick={() => open.mutate()}>
        Download proof<span className="sr-only"> for {ownership.display_name}</span>
      </Button>
      {open.error && <FormError message={errorMessage(open.error)} />}
    </>
  );
}

const endForm = z.object({ valid_until: day });
const shareHint = "In percent. Leave it empty when it is not known.";

type Saved = { onClose: () => void; onDone: (message: string) => Promise<unknown> };

const newOwner = z.object({
  resident_id: chosen("Choose a person."),
  share_basis_points: share,
  valid_from: day,
  valid_until: optionalDay,
});

function AddOwner({ unit, onClose, onDone }: { unit: Unit } & Saved) {
  const [person, setPerson] = useState<Person | null>(null);
  return (
    <FormDialog
      title={`Add an owner to ${unit.code}`}
      schema={newOwner}
      defaults={{ resident_id: "", share_basis_points: "", valid_from: "", valid_until: "" }}
      save="Add owner"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/units/{unitId}/ownerships", {
            params: { path: { unitId: unit.id } },
            body,
          }),
        );
        await onDone(`${person?.name} was added and now waits for verification.`);
      }}
    >
      {(form) => (
        <>
          <p>
            For a unit that was sold, use “Transfer ownership”. It ends the earlier owners on the
            same day.
          </p>
          <PersonField
            label="Owner"
            error={form.formState.errors.resident_id?.message}
            value={person}
            onChange={(next) => {
              setPerson(next);
              form.setValue("resident_id", next?.id ?? "", {
                shouldValidate: form.formState.isSubmitted,
              });
            }}
          />
          <Input
            form={form}
            name="share_basis_points"
            inputMode="decimal"
            label="Share (optional)"
            hint={shareHint}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="valid_from" type="date" label="Owner since" />
            <Input
              form={form}
              name="valid_until"
              type="date"
              label="No longer owner from (optional)"
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}

const transferForm = z.object({
  on: day,
  owners: z
    .array(z.object({ resident_id: z.string(), name: z.string(), share_basis_points: share }))
    .min(1, "Choose at least one new owner."),
});
type TransferForm = z.input<typeof transferForm>;

function Transfer({ unit, onClose, onDone }: { unit: Unit } & Saved) {
  return (
    <FormDialog
      title={`Transfer ${unit.code} to new owners`}
      schema={transferForm}
      defaults={{ on: "", owners: [] }}
      save="Transfer ownership"
      onClose={onClose}
      onSave={async ({ on, owners }) => {
        await call(
          api.POST("/units/{unitId}/transfer", {
            params: { path: { unitId: unit.id } },
            body: {
              on,
              owners: owners.map(({ resident_id, share_basis_points }) => ({
                resident_id,
                share_basis_points,
              })),
            },
          }),
        );
        await onDone(`${unit.code} was transferred. The new owners wait for verification.`);
      }}
    >
      {(form: Form<TransferForm>) => {
        const owners = form.watch("owners");
        const set = (next: TransferForm["owners"]) =>
          form.setValue("owners", next, { shouldValidate: form.formState.isSubmitted });
        const { errors } = form.formState;
        return (
          <>
            <p>
              Every present owner of {unit.code} stops being one on this day. The history keeps
              them.
            </p>
            <Input form={form} name="on" type="date" label="Date of transfer" />
            <PeopleField
              label="New owners"
              hint="Someone who keeps a share is named again."
              error={errors.owners?.message ?? errors.owners?.root?.message}
              people={owners.map((owner) => ({ id: owner.resident_id, name: owner.name }))}
              onAdd={(person) =>
                set([
                  ...owners,
                  {
                    resident_id: person.id,
                    name: person.name,
                    share_basis_points: owners.length ? "" : "100",
                  },
                ])
              }
              onRemove={(index) => set(owners.filter((_, i) => i !== index))}
            >
              {(index, person) => (
                <Input
                  form={form}
                  name={`owners.${index}.share_basis_points`}
                  inputMode="decimal"
                  label={`Share of ${person.name}`}
                  hint={shareHint}
                />
              )}
            </PeopleField>
          </>
        );
      }}
    </FormDialog>
  );
}

const accepted = ["application/pdf", "image/jpeg", "image/png"];

function AttachProof({
  ownership,
  onClose,
  onDone,
}: {
  ownership: Ownership;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const [file, setFile] = useState<File>();
  const [problem, setProblem] = useState<string>();
  const upload = useMutation({
    mutationFn: async (chosenFile: File) => {
      const form = new FormData();
      form.append("file", chosenFile);
      await call(
        api.PUT("/ownerships/{ownershipId}/proof", {
          params: { path: { ownershipId: ownership.id } },
          body: { file: "" }, // The type describes a file as text. The form below is what is sent.
          bodySerializer: () => form,
        }),
      );
      await onDone();
    },
  });
  return (
    <Dialog title={`Proof of ownership for ${ownership.display_name}`} onClose={onClose}>
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!file) setProblem("Choose a file.");
          else if (!accepted.includes(file.type)) setProblem("Choose a PDF, JPEG or PNG file.");
          else if (file.size > 10 * 1024 * 1024) setProblem("Choose a file of at most 10 MB.");
          else upload.mutate(file);
        }}
      >
        <FormError message={upload.error ? errorMessage(upload.error) : undefined} />
        <p>
          Such as the sale deed or share certificate. Only people who verify ownership can open it,
          and the audit trail records each time.
        </p>
        <Field label="File" hint="PDF, JPEG or PNG, up to 10 MB." error={problem}>
          {(props) => (
            <input
              type="file"
              accept={accepted.join(",")}
              {...props}
              onChange={(event) => {
                setProblem(undefined);
                setFile(event.target.files?.[0]);
              }}
            />
          )}
        </Field>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={upload.isPending}>
            Attach proof
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
