"use client";

import { useQuery } from "@tanstack/react-query";

import { ActionDialog, Done } from "@/components/forms";
import { Badge, Button, Facts, Loaded, PageHeader, Panel, Prose } from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { api, call } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { materialStatus } from "./words";

export function MaterialDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const path = { params: { path: { materialPassId: id } } };
  const query = useQuery({
    queryKey: ["material-pass", id],
    queryFn: async () => (await call(api.GET("/material-passes/{materialPassId}", path))).data,
    staleTime: 0,
  });
  const { open, done, show, close, finish } = useDialogs<{
    name: "approve" | "deny" | "cancel";
  }>();
  return (
    <Loaded query={query}>
      {(pass) => {
        const facts: [string, string | null][] = [
          [t("Things of"), pass.unit_code ?? t("The society")],
          [t("Taken by"), pass.carrier_name],
          [t("Vehicle"), pass.registration],
          [t("Leave on"), formatDay(pass.leaves_on)],
          [t("Back by"), pass.back_by && formatDay(pass.back_by)],
          [t("Asked for by"), `${pass.created_by}, ${atTime(pass.created_at)}`],
          [t("Decided by"), pass.decided_by],
          [t("Left"), pass.left_at && `${atTime(pass.left_at)}, ${pass.exit_gate_name}`],
          [t("Back"), pass.back_at && `${atTime(pass.back_at)}, ${pass.return_gate_name}`],
        ];
        const acts = gateGoesOn(me);
        return (
          <>
            <PageHeader
              title={t("Things that leave")}
              intro={
                <Badge attention={pass.status === "waiting" || pass.late}>
                  {pass.late ? t("Not back yet") : materialStatus[pass.status]}
                </Badge>
              }
            />
            <Done message={done} />
            <Panel className="space-y-6 p-6">
              <div className="text-xl">
                <Prose>{pass.items}</Prose>
              </div>
              <Facts items={facts.filter((fact): fact is [string, string] => !!fact[1])} />
              {acts && pass.can_decide && (
                <div className="space-y-3 border-t border-border pt-6">
                  <p className="text-lg font-medium">
                    {t("Somebody waits at the gate with these.")}
                  </p>
                  <div className="flex flex-wrap gap-3">
                    <Button
                      variant="primary"
                      className="min-h-14 text-lg"
                      onClick={() => show({ name: "approve" })}
                    >
                      {t("They may leave")}
                    </Button>
                    <Button className="min-h-14 text-lg" onClick={() => show({ name: "deny" })}>
                      {t("They stay here")}
                    </Button>
                  </div>
                </div>
              )}
              {acts && pass.can_cancel && (
                <Button onClick={() => show({ name: "cancel" })}>{t("Cancel this pass")}</Button>
              )}
            </Panel>
            {open && (
              <ActionDialog
                title={asks[open.name][0]}
                confirm={asks[open.name][1]}
                tone={open.name === "approve" ? "primary" : "danger"}
                onClose={close}
                onSave={async () => {
                  await call(
                    {
                      approve: () => api.POST("/material-passes/{materialPassId}/approve", path),
                      deny: () => api.POST("/material-passes/{materialPassId}/deny", path),
                      cancel: () => api.POST("/material-passes/{materialPassId}/cancel", path),
                    }[open.name](),
                  );
                  await finish(t("The gate has your answer."));
                }}
              >
                <p>{pass.items}</p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

const asks = {
  get approve() {
    return [t("May these things leave?"), t("They may leave")] as const;
  },
  get deny() {
    return [t("Shall these things stay here?"), t("They stay here")] as const;
  },
  get cancel() {
    return [t("Cancel this pass?"), t("Cancel the pass")] as const;
  },
};
