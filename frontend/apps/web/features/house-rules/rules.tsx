"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";

import { Button, Dialog, DialogActions, FormError, Loaded, Prose } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { useHouseRules } from "./data";

/** For writing to neighbours. When they change in meaning, `Rules` in backend/internal/manners goes up by one. */
export function RulesText({ own }: { own: string | null }) {
  return (
    <div className="space-y-4">
      <p>{t("These rules hold for adverts, messages, group notices and polls.")}</p>
      <ul className="list-disc space-y-2 pl-5">
        <li>{t("Stay polite. No insults, no threats, and no hate against anyone.")}</li>
        <li>{t("Write what is true, and do not cheat anybody.")}</li>
        <li>{t("Offer nothing that the law or your society forbids.")}</li>
        <li>{t("No sexual words or pictures.")}</li>
        <li>
          {t("Share nothing private about others, and no photo of a person who did not agree.")}
        </li>
      </ul>
      <p>
        {t(
          "Some words cannot be sent. If somebody breaks the rules, report it or block the person. The office can remove what they wrote, and can end their login.",
        )}
      </p>
      {own && (
        <div className="rounded-md bg-muted p-3">
          <p className="font-medium">{t("Rules of this society")}</p>
          <Prose>{own}</Prose>
        </div>
      )}
    </div>
  );
}

function RulesDialog({
  own,
  version,
  onClose,
}: {
  own: string | null;
  version: number;
  onClose: () => void;
}) {
  const { societyId } = useCurrent();
  const client = useQueryClient();
  const accept = useMutation({
    mutationFn: () =>
      call(
        api.POST("/societies/{societyId}/house-rules/accept", {
          params: { path: { societyId } },
          body: { version },
        }),
      ),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["house-rules", societyId] });
    },
  });
  return (
    <Dialog title={t("Before you write")} onClose={onClose}>
      <div className="space-y-4">
        <FormError message={accept.error ? errorMessage(accept.error) : undefined} />
        <RulesText own={own} />
        <DialogActions onCancel={onClose}>
          <Button variant="primary" busy={accept.isPending} onClick={() => accept.mutate()}>
            {t("I agree")}
          </Button>
        </DialogActions>
      </div>
    </Dialog>
  );
}

/** Whether the reader has to agree before writing. The office writes in the name of the society and does not. */
function useAsks(office: boolean) {
  const { may } = useCurrent();
  return may("community.advert.create") && !office;
}

/** Asks once, before the dialog in which somebody writes to neighbours. */
export function RulesFirst({
  office = false,
  onClose,
  children,
}: {
  office?: boolean;
  onClose: () => void;
  children: ReactNode;
}) {
  const asks = useAsks(office);
  const rules = useHouseRules(asks);
  if (asks && !rules.data) {
    return rules.error ? (
      <Dialog title={t("Before you write")} onClose={onClose}>
        <Loaded query={rules}>{() => null}</Loaded>
      </Dialog>
    ) : null;
  }
  if (asks && rules.data && !rules.data.accepted) {
    return <RulesDialog own={rules.data.own} version={rules.data.version} onClose={onClose} />;
  }
  return children;
}

/** The same, for a field that is on the screen already. */
export function RulesBefore({ children }: { children: ReactNode }) {
  const asks = useAsks(false);
  const rules = useHouseRules(asks);
  const [open, setOpen] = useState(false);
  if (!asks) return children;
  return (
    <Loaded query={rules}>
      {(now) =>
        now.accepted ? (
          children
        ) : (
          <div className="space-y-3 border-t border-border pt-4">
            <p>{t("Read the house rules and agree to them before you write.")}</p>
            <Button variant="primary" onClick={() => setOpen(true)}>
              {t("Read the house rules")}
            </Button>
            {open && (
              <RulesDialog own={now.own} version={now.version} onClose={() => setOpen(false)} />
            )}
          </div>
        )
      }
    </Loaded>
  );
}
