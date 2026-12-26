"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { z } from "zod";

import { FormDialog, Input, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type ClubListItem } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDay } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useClubs } from "./data";
import { standing } from "./words";

export function Clubs() {
  const { me, may, societyId } = useCurrent();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const clubs = useClubs();
  return (
    <>
      <PageHeader
        title="Clubs"
        intro={`The clubs of ${me.context.society_name}. Each has its own members, rules and accounts.`}
        action={
          may("club.club.create") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Add a club
            </Button>
          )
        }
      />
      <Loaded query={clubs}>
        {(rows) =>
          rows.length === 0 ? (
            <Panel>
              <Empty>There is no club yet.</Empty>
            </Panel>
          ) : (
            <Panel>
              <ul className="divide-y divide-border">
                {rows.map((club) => (
                  <li
                    key={club.id}
                    className="flex flex-wrap items-start justify-between gap-x-8 gap-y-2 px-4 py-5 sm:px-6"
                  >
                    <div className="max-w-prose min-w-0">
                      <h2>
                        <Link href={`/clubs/${club.id}`} className="link">
                          {club.name}
                        </Link>{" "}
                        {club.status === "closed" && <Badge>Closed</Badge>}
                      </h2>
                      {club.description && <p className="mt-1">{club.description}</p>}
                    </div>
                    <Yours club={club} />
                  </li>
                ))}
              </ul>
            </Panel>
          )
        }
      </Loaded>
      {open && (
        <FormDialog
          title="Add a club"
          schema={clubForm}
          defaults={{ name: "", description: "", contact: "", outsiders: false }}
          save="Add club"
          onClose={close}
          onSave={async ({ outsiders, ...body }) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/clubs", {
                params: { path: { societyId } },
                body: { ...body, accepts_outsiders: outsiders },
              }),
            );
            openNew(`/clubs/${data.id}`);
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label="Name" />
              <TextArea form={form} name="description" label="About the club (optional)" rows={3} />
              <Input
                form={form}
                name="contact"
                label="How to reach it (optional)"
                hint="Such as a phone number, or where its desk is."
              />
              <label className="flex min-h-11 items-center gap-2">
                <input type="checkbox" className="size-5" {...form.register("outsiders")} />
                People from outside the society can join
              </label>
              <p className="text-sm text-muted-foreground">
                After this, give someone the role of club manager under “People”. They set up plans,
                facilities and rules.
              </p>
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

const clubForm = z.object({
  name: text(80),
  description: optionalText(1000),
  contact: optionalText(200),
  outsiders: z.boolean(),
});

function Yours({ club }: { club: ClubListItem }) {
  if (club.membership) {
    const [words, attention] = standing(club.membership);
    return (
      <p className="sm:text-right">
        <Badge attention={attention}>{words}</Badge>
        <span className="block text-sm text-muted-foreground">
          {club.membership.plan_name}
          {club.membership.last_day && `, until ${formatDay(club.membership.last_day)}`}
        </span>
      </p>
    );
  }
  return club.can.some((permission) => permission.startsWith("club.")) ? (
    <Badge>You work here</Badge>
  ) : null;
}
