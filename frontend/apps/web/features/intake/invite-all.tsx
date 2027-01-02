"use client";

import { useState } from "react";

import { ActionDialog } from "@/components/forms";
import { Button, Notice, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

type Result = { invited: number; skipped: { resident_id: string; name: string; reason: string }[] };

/** Sends an invitation to everyone in the register who has an email address and no login. */
export function InviteAll() {
  const { me, societyId } = useCurrent();
  const [asking, setAsking] = useState(false);
  const [result, setResult] = useState<Result>();
  const [soFar, setSoFar] = useState(0);

  const invite = async () => {
    const all: Result = { invited: 0, skipped: [] };
    let after: string | undefined;
    do {
      const { data } = await call(
        api.POST("/societies/{societyId}/residents/invitations", {
          params: { path: { societyId } },
          body: { after },
        }),
      );
      all.invited += data.invited;
      all.skipped.push(...data.skipped);
      setSoFar(all.invited);
      after = data.next ?? undefined;
    } while (after);
    setResult(all);
    setAsking(false);
  };

  return (
    <Section title={t("3. Let people in")}>
      <p className="mb-3 max-w-prose text-muted-foreground">
        {t(
          "When everyone is in the register, invite all who have an email address and no login yet. Each gets an email with a link to choose a password.",
        )}
      </p>
      {result && (
        <div className="mb-3">
          <Notice tone="done">
            {t("{value} on the way.", {
              value:
                result.invited === 1
                  ? t("1 invitation is")
                  : t("{invited} invitations are", { invited: result.invited }),
            })}
            {result.skipped.length > 0 && (
              <ul className="mt-2 list-disc pl-5">
                {result.skipped.map((person) => (
                  <li key={person.resident_id}>
                    {person.name}: {person.reason}
                  </li>
                ))}
              </ul>
            )}
          </Notice>
        </div>
      )}
      <Button onClick={() => setAsking(true)}>{t("Invite everyone without a login")}</Button>
      {asking && (
        <ActionDialog
          title={t("Invite everyone without a login?")}
          confirm={t("Send invitations")}
          tone="primary"
          onSave={invite}
          onClose={() => setAsking(false)}
        >
          <p>
            {t(
              "Everyone in the register of {society_name} with an email address and no login gets an email now.",
              { society_name: me.context.society_name },
            )}
          </p>
          {soFar > 0 && <p role="status">{t("{soFar} sent so far.", { soFar })}</p>}
        </ActionDialog>
      )}
    </Section>
  );
}
