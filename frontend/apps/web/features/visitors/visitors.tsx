"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";

import { Done } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { atTime, passStatus, visitPurposes, visitStatus } from "@/features/gate/words";
import { api, call, type VisitListItem } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useAsked, useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { CodeDialog } from "./code";
import { InviteDialog, type Invited } from "./invite-dialog";
import { whenOf } from "./schedule";

export function useVisits(which: { too_long?: true } = {}) {
  const { societyId } = useCurrent();
  return usePages(["visits", societyId, which], (cursor) =>
    call(
      api.GET("/societies/{societyId}/visits", {
        params: { path: { societyId }, query: { ...which, cursor } },
      }),
    ),
  );
}

const pressed = "aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-white";

export function Visitors() {
  const { me, may, can, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "invite" } | { name: "code"; invited: Invited }
  >(useAsked("invite") && may("visitor.pass.create") ? { name: "invite" } : undefined);
  const invites = can("visitor.pass.create");
  const passes = usePages(["passes", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/visitor-passes", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  // A link on the home screen of the supervisor asks for these.
  const [tooLong, setTooLong] = useState(useSearchParams().has("too_long"));
  const visits = useVisits(tooLong ? { too_long: true } : {});
  return (
    <>
      <PageHeader
        title={t("Visitors")}
        intro={
          invites
            ? t(
                "Invite someone and send them the code. The gate then lets them in without asking you.",
              )
            : t("Whom residents invited, and who came.")
        }
        action={
          may("visitor.pass.create") && (
            <Button variant="primary" onClick={() => show({ name: "invite" })}>
              <Plus aria-hidden />
              {t("Invite a visitor")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <div className="space-y-10">
        <Section title={t("Invitations")}>
          <Loaded query={passes}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>{t("Nobody has been invited yet.")}</Empty>
                ) : (
                  <ul className="divide-y divide-border">
                    {rows.map((pass) => (
                      <li key={pass.id} className="px-4 py-3">
                        <p className="flex flex-wrap items-center gap-x-3">
                          <Link href={`/visitors/${pass.id}`} className="link">
                            {pass.visitor_name}
                          </Link>
                          <Badge>{passStatus[pass.status]}</Badge>
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {pass.unit_code}, {whenOf(pass)}
                        </p>
                      </li>
                    ))}
                  </ul>
                )}
                <LoadMore query={passes} />
              </Panel>
            )}
          </Loaded>
        </Section>
        <Section
          title={t("Who came")}
          action={
            can("security.override.review") && (
              <Button
                aria-pressed={tooLong}
                className={pressed}
                onClick={() => setTooLong(!tooLong)}
              >
                {t("Only those inside for a long time")}
              </Button>
            )
          }
        >
          <Loaded query={visits}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>
                    {tooLong ? t("Nobody is inside for a long time.") : t("Nobody has come yet.")}
                  </Empty>
                ) : (
                  <VisitList rows={rows} />
                )}
                <LoadMore query={visits} />
              </Panel>
            )}
          </Loaded>
        </Section>
      </div>
      {open?.name === "invite" && (
        <InviteDialog
          onClose={close}
          onDone={(invited) =>
            finish(t("{name} is invited.", { name: invited.name }), { name: "code", invited })
          }
        />
      )}
      {open?.name === "code" && (
        <CodeDialog
          code={open.invited.code}
          name={open.invited.name}
          about={t("You are invited to {society_name}: {when}.", {
            society_name: me.context.society_name,
            when: open.invited.when,
          })}
          onClose={close}
        />
      )}
    </>
  );
}

function VisitList({ rows }: { rows: VisitListItem[] }) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Visitor")}</th>
          <th scope="col">{t("Unit")}</th>
          <th scope="col">{t("Came")}</th>
          <th scope="col">{t("Left")}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((visit) => (
          <tr key={visit.id}>
            <td>
              <Link href={`/visits/${visit.id}`} className="link">
                {visit.visitor_name}
              </Link>
              <p className="text-sm text-muted-foreground">{visitPurposes[visit.purpose]}</p>
            </td>
            <td data-label={t("Unit")}>
              {visit.unit_code ?? (visit.kind === "society" ? t("The society") : "")}
            </td>
            <td data-label={t("Came")}>
              {visit.entered_at ? (
                atTime(visit.entered_at)
              ) : (
                <Badge attention={visit.status === "waiting"}>{visitStatus[visit.status]}</Badge>
              )}
            </td>
            <td data-label={t("Left")}>
              {visit.left_at ? (
                atTime(visit.left_at)
              ) : visit.too_long ? (
                <Badge attention>{t("Inside for a long time")}</Badge>
              ) : visit.entered_at ? (
                t("Still inside")
              ) : (
                ""
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
