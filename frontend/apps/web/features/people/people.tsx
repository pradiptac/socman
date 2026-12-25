"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import {
  Badge,
  Button,
  ConfirmDialog,
  Dialog,
  DialogActions,
  Empty,
  Field,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
} from "@/components/ui";
import { useGates } from "@/features/gate/gates";
import { api, call, type Member } from "@/lib/api/client";
import { contextLabel } from "@/lib/contexts";
import { email, showErrors, text, useIdempotencyKey } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { belongsToGate, isRoleOf, useRoles } from "@/lib/roles";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

type Open = { name: "invite" } | { name: "role" | "remove"; member: Member };

export function People() {
  const { me, can } = useCurrent();
  const client = useQueryClient();
  const [open, setOpen] = useState<Open>();
  const [done, setDone] = useState<string>();
  const members = usePages(["members"], (cursor) =>
    call(api.GET("/iam/memberships", { params: { query: { cursor } } })),
  );
  const place = contextLabel(me.context).name;
  const mayManage = can("iam.membership.manage") && !me.context.read_only;
  const mayAssign = can("iam.role.assign") && !me.context.read_only;

  const close = () => setOpen(undefined);
  const finish = (message: string) => {
    close();
    setDone(message);
    void client.invalidateQueries({ queryKey: ["assignments"] });
    return client.invalidateQueries({ queryKey: ["members"] });
  };

  return (
    <>
      <PageHeader
        title="People"
        intro={
          me.context.kind === "tenant"
            ? `Staff of ${place}. Each society keeps its own list.`
            : me.context.kind === "society"
              ? `Everyone who works for ${place} or helps to run it. Owners and occupants are under Residents.`
              : `Everyone who can sign in to ${place}.`
        }
        action={
          mayManage && (
            <Button variant="primary" onClick={() => setOpen({ name: "invite" })}>
              Invite someone
            </Button>
          )
        }
      />
      {done && (
        <div className="mb-4">
          <Notice>{done}</Notice>
        </div>
      )}
      <Loaded query={members}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nobody has been added yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Added</th>
                    <th scope="col">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((member) => {
                    const self = member.user_id === me.user.id;
                    return (
                      <tr key={member.id}>
                        <td>
                          <p className="font-semibold">
                            {member.display_name}
                            {self && <span className="font-normal text-muted"> (you)</span>}
                          </p>
                          <p className="text-sm break-all text-muted">{member.email}</p>
                          {member.from_company && (
                            <p className="mt-1">
                              <Badge>Sent by the management company</Badge>
                            </p>
                          )}
                          {member.pending && (
                            <p className="mt-1">
                              <Badge attention>Has not set a password yet</Badge>
                            </p>
                          )}
                        </td>
                        <td data-label="Added">{formatDate(member.created_at)}</td>
                        <td className="sm:text-right">
                          {!self && (
                            <div className="flex flex-wrap gap-x-4 sm:justify-end">
                              {mayAssign && (
                                <Button
                                  variant="quiet"
                                  onClick={() => setOpen({ name: "role", member })}
                                >
                                  Give a role
                                  <span className="sr-only"> to {member.display_name}</span>
                                </Button>
                              )}
                              {mayManage && (
                                <Button
                                  variant="quiet"
                                  onClick={() => setOpen({ name: "remove", member })}
                                >
                                  Remove<span className="sr-only"> {member.display_name}</span>
                                </Button>
                              )}
                            </div>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            )}
            <LoadMore query={members} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "invite" && (
        <Invite
          place={place}
          withRoles={mayAssign}
          onClose={close}
          onDone={(name) =>
            finish(
              `${name} was added to ${place}. Someone new to CommunityOS gets an email to set a password; anyone else will find ${place} in their workspaces.`,
            )
          }
        />
      )}
      {open?.name === "role" && (
        <GiveRole
          member={open.member}
          place={place}
          onClose={close}
          onDone={(role) => finish(`${open.member.display_name} now has the role ${role}.`)}
        />
      )}
      {open?.name === "remove" && (
        <RemoveMember
          member={open.member}
          place={place}
          onClose={close}
          onDone={() => finish(`${open.member.display_name} was removed from ${place}.`)}
        />
      )}
    </>
  );
}

/** Roles that can be given in the active workspace. */
function useAssignableRoles(enabled = true) {
  const { me } = useCurrent();
  const roles = useRoles(enabled);
  return {
    ...roles,
    data: roles.data?.filter((role) => isRoleOf(role, me.context.kind)),
  };
}

/** The gates at which someone can work, for the roles that belong to one. */
function useGateChoice(enabled: boolean) {
  const gates = useGates(enabled);
  return gates.data?.filter((gate) => gate.status === "active") ?? [];
}

const chooseGate = "Choose the gate.";

const invitation = z.object({
  display_name: text(120),
  email,
  roles: z.array(z.string()),
  gate_id: z.string(),
});

function Invite({
  place,
  withRoles,
  onClose,
  onDone,
}: {
  place: string;
  withRoles: boolean;
  onClose: () => void;
  onDone: (name: string) => void;
}) {
  const key = useIdempotencyKey();
  const roles = useAssignableRoles(withRoles);
  const { register, handleSubmit, setError, control, formState } = useForm({
    resolver: zodResolver(invitation),
    defaultValues: { display_name: "", email: "", roles: [] as string[], gate_id: "" },
  });
  const { errors, isSubmitting } = formState;
  const chosen = useWatch({ control, name: "roles" });
  const atGate = !!roles.data?.some((role) => belongsToGate(role) && chosen.includes(role.code));
  const gates = useGateChoice(atGate);
  const submit = handleSubmit(async ({ gate_id, ...values }) => {
    if (atGate && !gate_id) return setError("gate_id", { message: chooseGate });
    const body = { ...values, gate_id: atGate ? gate_id : null };
    try {
      await call(
        api.POST("/iam/memberships", {
          params: { header: { "Idempotency-Key": key(body) } },
          body,
        }),
      );
      onDone(body.display_name);
    } catch (error) {
      showErrors(error, setError, ["display_name", "email", "gate_id"]);
    }
  });
  return (
    <Dialog title={`Invite someone to ${place}`} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={errors.root?.message} />
        <Field label="Name" error={errors.display_name?.message}>
          {(props) => <input autoComplete="off" {...props} {...register("display_name")} />}
        </Field>
        <Field label="Email" error={errors.email?.message}>
          {(props) => <input type="email" autoComplete="off" {...props} {...register("email")} />}
        </Field>
        {withRoles && (
          <fieldset>
            <legend className="font-medium">Roles</legend>
            <p className="mb-2 text-sm text-muted">
              Without a role this person can sign in but sees nothing here.
            </p>
            <Loaded query={roles}>
              {(list) => (
                <div className="max-h-64 overflow-y-auto rounded-md border border-line p-2">
                  {list.map((role) => (
                    <label
                      key={role.code}
                      className="flex cursor-pointer gap-3 rounded px-2 py-2 hover:bg-wall"
                    >
                      <input
                        type="checkbox"
                        value={role.code}
                        className="mt-1 size-4 shrink-0 accent-accent"
                        {...register("roles")}
                      />
                      <span>
                        <span className="block font-medium">{role.name}</span>
                        <span className="block text-sm text-muted">{role.description}</span>
                      </span>
                    </label>
                  ))}
                </div>
              )}
            </Loaded>
          </fieldset>
        )}
        {atGate && (
          <Field label="Gate" error={errors.gate_id?.message}>
            {(props) => (
              <select {...props} {...register("gate_id")}>
                <option value="">Choose a gate</option>
                {gates.map((gate) => (
                  <option key={gate.id} value={gate.id}>
                    {gate.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
        )}
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={isSubmitting}>
            Invite
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

const roleForm = z.object({
  role: z.string().min(1, "Choose a role."),
  gate_id: z.string(),
  until: z.string(),
});

function GiveRole({
  member,
  place,
  onClose,
  onDone,
}: {
  member: Member;
  place: string;
  onClose: () => void;
  onDone: (role: string) => void;
}) {
  const roles = useAssignableRoles();
  const { register, handleSubmit, setError, control, formState } = useForm({
    resolver: zodResolver(roleForm),
    defaultValues: { role: "", gate_id: "", until: "" },
  });
  const { errors, isSubmitting } = formState;
  const picked = useWatch({ control, name: "role" });
  const atGate = !!roles.data?.some((role) => belongsToGate(role) && role.code === picked);
  const gates = useGateChoice(atGate);
  const submit = handleSubmit(async ({ role, gate_id, until }) => {
    if (atGate && !gate_id) return setError("gate_id", { message: chooseGate });
    try {
      await call(
        api.POST("/iam/role-assignments", {
          body: {
            user_id: member.user_id,
            role,
            gate_id: atGate ? gate_id : null,
            // Through the end of the chosen day, where the administrator is.
            valid_until: until ? new Date(`${until}T23:59:59`).toISOString() : null,
          },
        }),
      );
      onDone(roles.data?.find((r) => r.code === role)?.name ?? role);
    } catch (error) {
      showErrors(error, setError, ["role", "gate_id"]);
    }
  });
  return (
    <Dialog title={`Give ${member.display_name} a role`} onClose={onClose}>
      <Loaded query={roles}>
        {(list) => (
          <form onSubmit={submit} noValidate className="space-y-4">
            <p>The role applies in {place} only.</p>
            <FormError message={errors.root?.message} />
            <Field label="Role" error={errors.role?.message}>
              {(props) => (
                <select {...props} {...register("role")}>
                  <option value="">Choose a role</option>
                  {list.map((role) => (
                    <option key={role.code} value={role.code}>
                      {role.name}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            {atGate && (
              <Field label="Gate" error={errors.gate_id?.message}>
                {(props) => (
                  <select {...props} {...register("gate_id")}>
                    <option value="">Choose a gate</option>
                    {gates.map((gate) => (
                      <option key={gate.id} value={gate.id}>
                        {gate.name}
                      </option>
                    ))}
                  </select>
                )}
              </Field>
            )}
            <Field
              label="Last day (optional)"
              hint="The role ends by itself after this day."
              error={errors.until?.message}
            >
              {(props) => <input type="date" {...props} {...register("until")} />}
            </Field>
            <DialogActions onCancel={onClose}>
              <Button type="submit" variant="primary" busy={isSubmitting}>
                Give role
              </Button>
            </DialogActions>
          </form>
        )}
      </Loaded>
    </Dialog>
  );
}

function RemoveMember({
  member,
  place,
  onClose,
  onDone,
}: {
  member: Member;
  place: string;
  onClose: () => void;
  onDone: () => void;
}) {
  const remove = useMutation({
    mutationFn: () =>
      call(
        api.DELETE("/iam/memberships/{membershipId}", {
          params: { path: { membershipId: member.id } },
        }),
      ),
    onSuccess: onDone,
  });
  return (
    <ConfirmDialog
      title={`Remove ${member.display_name}?`}
      confirm="Remove person"
      mutation={remove}
      onClose={onClose}
    >
      <p>
        They lose access to {place} and every role they have here. Records they made stay. You can
        invite them again later.
      </p>
    </ConfirmDialog>
  );
}
