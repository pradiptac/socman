"use client";

import { useState } from "react";

import { ActionDialog } from "@/components/forms";
import { Button, Notice, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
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
    <Section title="3. Let people in">
      <p className="mb-3 max-w-prose text-muted-foreground">
        When everyone is in the register, invite all who have an email address and no login yet.
        Each gets an email with a link to choose a password.
      </p>
      {result && (
        <div className="mb-3">
          <Notice tone="done">
            {result.invited === 1 ? "1 invitation is" : `${result.invited} invitations are`} on the
            way.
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
      <Button onClick={() => setAsking(true)}>Invite everyone without a login</Button>
      {asking && (
        <ActionDialog
          title="Invite everyone without a login?"
          confirm="Send invitations"
          tone="primary"
          onSave={invite}
          onClose={() => setAsking(false)}
        >
          <p>
            Everyone in the register of {me.context.society_name} with an email address and no login
            gets an email now.
          </p>
          {soFar > 0 && <p role="status">{soFar} sent so far.</p>}
        </ActionDialog>
      )}
    </Section>
  );
}
