"use client";

import { Plus } from "lucide-react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useForm, useWatch, type UseFormRegisterReturn } from "react-hook-form";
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
import { useTeams } from "@/features/maintenance/teams";
import { api, call, type Member, type Role } from "@/lib/api/client";
import { contextLabel } from "@/lib/contexts";
import { email, showErrors, text, useIdempotencyKey } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { useClubs } from "@/features/clubs/data";
import { say, t } from "@/lib/language";
import { belongsToClub, belongsToGate, isRoleOf, teamOf, useRoles } from "@/lib/roles";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";
import { roleDuties, roleName } from "@/lib/standard-names";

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
        title={t("People")}
        intro={
          me.context.kind === "tenant"
            ? t("Staff of {place}. Each society keeps its own list.", { place })
            : me.context.kind === "society"
              ? t(
                  "Everyone who works for {place} or helps to run it. Owners and occupants are under Residents.",
                  { place },
                )
              : t("Everyone who can sign in to {place}.", { place })
        }
        action={
          mayManage && (
            <Button variant="primary" onClick={() => setOpen({ name: "invite" })}>
              <Plus aria-hidden />
              {t("Invite someone")}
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
              <Empty>{t("Nobody has been added yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Name")}</th>
                    <th scope="col">{t("Added")}</th>
                    <th scope="col">
                      <span className="sr-only">{t("Actions")}</span>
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
                            {self && (
                              <span className="font-normal text-muted-foreground">
                                {" "}
                                {t("(you)")}
                              </span>
                            )}
                          </p>
                          <p className="text-sm break-all text-muted-foreground">{member.email}</p>
                          {member.from_company && (
                            <p className="mt-1">
                              <Badge>{t("Sent by the management company")}</Badge>
                            </p>
                          )}
                          {member.added_by_company && (
                            <p className="mt-1">
                              <Badge>{t("Added by the management company")}</Badge>
                            </p>
                          )}
                          {member.pending && (
                            <p className="mt-1">
                              <Badge attention>{t("Has not set a password yet")}</Badge>
                            </p>
                          )}
                        </td>
                        <td data-label={t("Added")}>{formatDate(member.created_at)}</td>
                        <td className="sm:text-right">
                          {!self && (
                            <div className="flex flex-wrap gap-x-4 sm:justify-end">
                              {mayAssign && (
                                <Button
                                  variant="quiet"
                                  onClick={() => setOpen({ name: "role", member })}
                                >
                                  {t("Give a role")}
                                  <span className="sr-only">
                                    {" "}
                                    {t("to {display_name}", { display_name: member.display_name })}
                                  </span>
                                </Button>
                              )}
                              {mayManage && (
                                <Button
                                  variant="quiet"
                                  onClick={() => setOpen({ name: "remove", member })}
                                >
                                  {t("Remove")}
                                  <span className="sr-only"> {member.display_name}</span>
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
              t(
                "{name} was added to {place}. Someone new to CommunityOS gets an email to set a password; anyone else will find {place2} in their workspaces.",
                { name, place, place2: place },
              ),
            )
          }
        />
      )}
      {open?.name === "role" && (
        <GiveRole
          member={open.member}
          place={place}
          onClose={close}
          onDone={(role) =>
            finish(
              t("{display_name} now has the role {role}.", {
                display_name: open.member.display_name,
                role,
              }),
            )
          }
        />
      )}
      {open?.name === "remove" && (
        <RemoveMember
          member={open.member}
          place={place}
          onClose={close}
          onDone={() =>
            finish(
              t("{display_name} was removed from {place}.", {
                display_name: open.member.display_name,
                place,
              }),
            )
          }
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

/** Where the chosen roles count, for those that belong to one gate, one team or one club. */
function usePlaces(roles: Role[]) {
  const atGate = roles.some(belongsToGate);
  const inClub = roles.some(belongsToClub);
  const kinds = roles.map(teamOf);
  const inTeam = kinds.some((kind) => kind !== "none");
  const needsTeam = kinds.includes("needed");
  const gates = useGates(atGate);
  const teams = useTeams(inTeam);
  const clubs = useClubs(inClub);
  return {
    atGate,
    inTeam,
    inClub,
    needsTeam,
    gates: active(gates.data),
    teams: active(teams.data),
    clubs: active(clubs.data),
    /** What is sent, and the field that still has to be filled in. */
    read(values: { gate_id: string; department_id: string; club_id: string }) {
      return {
        gate_id: atGate ? values.gate_id : null,
        department_id: (inTeam && values.department_id) || null,
        club_id: inClub ? values.club_id : null,
        missing: (atGate && !values.gate_id
          ? { field: "gate_id", message: t("Choose the gate.") }
          : needsTeam && !values.department_id
            ? { field: "department_id", message: t("Choose the team.") }
            : inClub && !values.club_id
              ? { field: "club_id", message: t("Choose the club.") }
              : undefined) as
          { field: "gate_id" | "department_id" | "club_id"; message: string } | undefined,
      };
    },
  };
}

const active = <T extends { status: string }>(places: T[] | undefined) =>
  places?.filter((place) => place.status === "active") ?? [];

function PlaceFields({
  places,
  errors,
  gate,
  team,
  club,
}: {
  places: ReturnType<typeof usePlaces>;
  errors: Partial<Record<"gate_id" | "department_id" | "club_id", { message?: string }>>;
  gate: UseFormRegisterReturn;
  team: UseFormRegisterReturn;
  club: UseFormRegisterReturn;
}) {
  const options = (rows: { id: string; name: string }[]) =>
    rows.map((row) => (
      <option key={row.id} value={row.id}>
        {row.name}
      </option>
    ));
  return (
    <>
      {places.atGate && (
        <Field label={t("Gate")} error={errors.gate_id?.message}>
          {(props) => (
            <select {...props} {...gate}>
              <option value="">{t("Choose a gate")}</option>
              {options(places.gates)}
            </select>
          )}
        </Field>
      )}
      {places.inTeam && (
        <Field
          label={t("Maintenance team")}
          hint={t("It gets the requests that this person sees.")}
          error={errors.department_id?.message}
        >
          {(props) => (
            <select {...props} {...team}>
              <option value="">{places.needsTeam ? t("Choose a team") : t("All teams")}</option>
              {options(places.teams)}
            </select>
          )}
        </Field>
      )}
      {places.inClub && (
        <Field label={t("Club")} error={errors.club_id?.message}>
          {(props) => (
            <select {...props} {...club}>
              <option value="">{t("Choose a club")}</option>
              {options(places.clubs)}
            </select>
          )}
        </Field>
      )}
    </>
  );
}

const invitation = z.object({
  display_name: text(120),
  email,
  roles: z.array(z.string()),
  gate_id: z.string(),
  department_id: z.string(),
  club_id: z.string(),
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
    defaultValues: {
      display_name: "",
      email: "",
      roles: [] as string[],
      gate_id: "",
      department_id: "",
      club_id: "",
    },
  });
  const { errors, isSubmitting } = formState;
  const chosen = useWatch({ control, name: "roles" });
  const places = usePlaces(roles.data?.filter((role) => chosen.includes(role.code)) ?? []);
  const submit = handleSubmit(async (values) => {
    const { missing, ...place } = places.read(values);
    if (missing) return setError(missing.field, { message: missing.message });
    const body = { ...values, ...place };
    try {
      await call(
        api.POST("/iam/memberships", {
          params: { header: { "Idempotency-Key": key(body) } },
          body,
        }),
      );
      onDone(body.display_name);
    } catch (error) {
      showErrors(error, setError, ["display_name", "email", "gate_id", "department_id", "club_id"]);
    }
  });
  return (
    <Dialog title={t("Invite someone to {place}", { place })} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={errors.root?.message} />
        <Field label={t("Name")} error={errors.display_name?.message}>
          {(props) => <input autoComplete="off" {...props} {...register("display_name")} />}
        </Field>
        <Field label={t("Email")} error={errors.email?.message}>
          {(props) => <input type="email" autoComplete="off" {...props} {...register("email")} />}
        </Field>
        {withRoles && (
          <fieldset>
            <legend className="font-medium">{t("Roles")}</legend>
            <p className="mb-2 text-sm text-muted-foreground">
              {t("Without a role this person can sign in but sees nothing here.")}
            </p>
            <Loaded query={roles}>
              {(list) => (
                <div className="max-h-64 overflow-y-auto rounded-md border border-border p-2">
                  {list.map((role) => (
                    <label
                      key={role.code}
                      className="flex cursor-pointer gap-3 rounded px-2 py-2 hover:bg-muted"
                    >
                      <input
                        type="checkbox"
                        value={role.code}
                        className="mt-1 size-4 shrink-0 accent-primary"
                        {...register("roles")}
                      />
                      <span>
                        <span className="block font-medium">{roleName(role.name)}</span>
                        <span className="block text-sm text-muted-foreground">
                          {roleDuties(role.description)}
                        </span>
                      </span>
                    </label>
                  ))}
                </div>
              )}
            </Loaded>
          </fieldset>
        )}
        <PlaceFields
          places={places}
          errors={errors}
          gate={register("gate_id")}
          team={register("department_id")}
          club={register("club_id")}
        />
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={isSubmitting}>
            {t("Invite")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

const roleForm = z.object({
  role: z.string().min(1, say("Choose a role.")),
  gate_id: z.string(),
  department_id: z.string(),
  club_id: z.string(),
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
    defaultValues: { role: "", gate_id: "", department_id: "", club_id: "", until: "" },
  });
  const { errors, isSubmitting } = formState;
  const picked = useWatch({ control, name: "role" });
  const places = usePlaces(roles.data?.filter((role) => role.code === picked) ?? []);
  const submit = handleSubmit(async ({ role, until, ...values }) => {
    const { missing, ...place } = places.read(values);
    if (missing) return setError(missing.field, { message: missing.message });
    try {
      await call(
        api.POST("/iam/role-assignments", {
          body: {
            user_id: member.user_id,
            role,
            ...place,
            // Through the end of the chosen day, where the administrator is.
            valid_until: until ? new Date(`${until}T23:59:59`).toISOString() : null,
          },
        }),
      );
      onDone(roles.data?.find((r) => r.code === role)?.name ?? role);
    } catch (error) {
      showErrors(error, setError, ["role", "gate_id", "department_id", "club_id"]);
    }
  });
  return (
    <Dialog
      title={t("Give {display_name} a role", { display_name: member.display_name })}
      onClose={onClose}
    >
      <Loaded query={roles}>
        {(list) => (
          <form onSubmit={submit} noValidate className="space-y-4">
            <p>{t("The role applies in {place} only.", { place })}</p>
            <FormError message={errors.root?.message} />
            <Field label={t("Role")} error={errors.role?.message}>
              {(props) => (
                <select {...props} {...register("role")}>
                  <option value="">{t("Choose a role")}</option>
                  {list.map((role) => (
                    <option key={role.code} value={role.code}>
                      {roleName(role.name)}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <PlaceFields
              places={places}
              errors={errors}
              gate={register("gate_id")}
              team={register("department_id")}
              club={register("club_id")}
            />
            <Field
              label={t("Last day (optional)")}
              hint={t("The role ends by itself after this day.")}
              error={errors.until?.message}
            >
              {(props) => <input type="date" {...props} {...register("until")} />}
            </Field>
            <DialogActions onCancel={onClose}>
              <Button type="submit" variant="primary" busy={isSubmitting}>
                {t("Give role")}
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
      title={t("Remove {display_name}?", { display_name: member.display_name })}
      confirm={t("Remove person")}
      mutation={remove}
      onClose={onClose}
    >
      <p>
        {t(
          "They lose access to {place} and every role they have here. Records they made stay. You can invite them again later.",
          { place },
        )}
      </p>
    </ConfirmDialog>
  );
}
