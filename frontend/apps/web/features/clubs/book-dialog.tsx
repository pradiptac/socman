"use client";

import { useState } from "react";
import { z } from "zod";

import { FormDialog } from "@/components/forms";
import { Button, Dialog, Loaded } from "@/components/ui";
import { api, call, type Club, type ClubMembership, type NewClubBooking } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";

import { useMembership } from "./data";
import { useMayIn } from "./frame";
import { MemberField, type PickedMember } from "./member-field";
import { bookingPrice, cancelRules, count } from "./words";

type Target = Pick<NewClubBooking, "session_id" | "facility_id" | "starts_at" | "resource_id">;

/** Who comes, what it costs, and what happens if they cancel. */
export function BookDialog({
  club,
  title,
  when,
  rules,
  full,
  most,
  target,
  onClose,
  onDone,
}: {
  club: Club;
  title: string;
  when: string;
  rules: { whole: boolean; price_minor: number; guest_fee_minor: number; max_guests: number };
  /** Without a free place it is the waiting list that they join. */
  full: boolean;
  /** For how many people there is room. */
  most: number;
  target: Target;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const staff = useMayIn(club)("club.booking.create");
  const own = club.membership?.state === "current" ? club.membership : null;
  const [member, setMember] = useState<PickedMember | null>(
    own && { id: own.id, name: own.name, about: "" },
  );
  const membership = useMembership(member?.id);
  if (!member) {
    return (
      <Dialog title={title} onClose={onClose}>
        <div className="space-y-4">
          <p>{when}</p>
          <MemberField clubId={club.id} label="Who is it for?" value={null} onChange={setMember} />
        </div>
        <div className="mt-6 flex justify-end">
          <Button onClick={onClose}>Cancel</Button>
        </div>
      </Dialog>
    );
  }
  if (!membership.data) {
    return (
      <Dialog title={title} onClose={onClose}>
        <Loaded query={membership}>{() => null}</Loaded>
      </Dialog>
    );
  }
  return (
    <Details
      key={member.id}
      {...{ club, title, when, rules, full, most, target, onClose, onDone }}
      membership={membership.data}
      forOther={member.id !== own?.id}
      onOther={staff ? () => setMember(null) : undefined}
    />
  );
}

function Details({
  club,
  title,
  when,
  rules,
  full,
  most,
  target,
  membership,
  forOther,
  onOther,
  onClose,
  onDone,
}: Omit<Parameters<typeof BookDialog>[0], never> & {
  membership: ClubMembership;
  forOther: boolean;
  onOther?: () => void;
}) {
  const { people } = membership;
  const first = people.find((person) => person.you) ?? people[0];
  const names = (typed: string) =>
    typed
      .split("\n")
      .map((name) => name.trim())
      .filter(Boolean);
  const form = z
    .object({
      person_ids: z.array(z.string()).min(1, "Choose at least one member."),
      guests: z
        .string()
        .transform(names)
        .refine((list) => list.length <= rules.max_guests, {
          message: `At most ${count(rules.max_guests, "guest", "guests")} can come along.`,
        }),
    })
    .refine((values) => values.person_ids.length + values.guests.length <= most, {
      path: ["person_ids"],
      message: `There is room for ${count(most, "person", "people")}.`,
    });
  return (
    <FormDialog
      title={title}
      schema={form}
      defaults={{ person_ids: first ? [first.id] : [], guests: "" }}
      save={full ? "Join the waiting list" : "Book"}
      onClose={onClose}
      onSave={async (values, key) => {
        const { data } = await call(
          api.POST("/clubs/{clubId}/bookings", {
            params: { path: { clubId: club.id }, header: { "Idempotency-Key": key } },
            body: {
              ...target,
              ...values,
              membership_id: forOther ? membership.id : null,
              wait: full,
            },
          }),
        );
        onDone(data.id);
      }}
    >
      {(fields) => {
        const { errors } = fields.formState;
        const chosen = fields.watch("person_ids");
        const guests = names(fields.watch("guests"));
        const price = bookingPrice(rules, chosen.length, guests.length);
        return (
          <>
            <p className="text-lg font-medium">{when}</p>
            {onOther && (
              <p className="flex flex-wrap items-center gap-x-3 rounded-md bg-muted px-3">
                <span>
                  For <strong className="font-semibold">{membership.name}</strong>
                </span>
                <Button variant="quiet" onClick={onOther}>
                  Another member
                </Button>
              </p>
            )}
            <fieldset>
              <legend className="font-medium">Who comes</legend>
              <div className="flex flex-wrap gap-x-6">
                {people.map((person) => (
                  <label key={person.id} className="flex min-h-11 items-center gap-2">
                    <input
                      type="checkbox"
                      value={person.id}
                      className="size-5"
                      {...fields.register("person_ids")}
                    />
                    {person.name}
                  </label>
                ))}
              </div>
              {errors.person_ids && (
                <p className="text-sm font-medium text-destructive">{errors.person_ids.message}</p>
              )}
            </fieldset>
            {rules.max_guests > 0 && (
              <label className="block space-y-1">
                <span className="block font-medium">Guests (optional)</span>
                <span className="block text-sm text-muted-foreground">
                  One name on each line, at most {rules.max_guests}. The member answers for them.
                </span>
                <textarea
                  rows={Math.min(3, rules.max_guests + 1)}
                  className="control"
                  aria-invalid={!!errors.guests}
                  {...fields.register("guests", { deps: ["person_ids"] })}
                />
                {errors.guests && (
                  <span className="block text-sm font-medium text-destructive">
                    {errors.guests.message as string}
                  </span>
                )}
              </label>
            )}
            <div className="rounded-md bg-muted px-4 py-3">
              <p className="text-lg font-semibold" aria-live="polite">
                {price === 0 ? "Free" : formatMoney(price, club.currency)}
              </p>
              <p className="text-sm">
                {full
                  ? `You pay only if you get a place. The first in the list gets one by itself until ${count(club.waitlist_until_hours, "hour", "hours")} before the start.`
                  : price > 0
                    ? cancelRules(club)
                    : "Cancel it if nobody can come, so that others get the place."}
              </p>
            </div>
          </>
        );
      }}
    </FormDialog>
  );
}
