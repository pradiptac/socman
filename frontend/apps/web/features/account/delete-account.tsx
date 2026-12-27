"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input } from "@/components/forms";
import { Button, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { clearDevice } from "@/features/gate/offline/sync";
import { forgetDrafts } from "@/features/maintenance/use-draft";
import { forgetReminder } from "@/features/messages/app";
import { api, call, type AccountHurdle } from "@/lib/api/client";
import { say, t } from "@/lib/language";
import { leaveFor } from "@/lib/session";

import { DeletionWords } from "./deletion-words";

const form = z.object({ password: z.string().min(1, say("Enter your password.")) });

function hurdle({ kind, where }: AccountHurdle) {
  switch (kind) {
    case "on_duty":
      return t("You are on duty at the gate. End your shift first.");
    case "only_administrator":
      return t("You are the only administrator of {where}. Name another one first.", { where });
    case "works_here":
      return t("You work for CommunityOS. Ask a colleague to end your access first.");
  }
}

export function DeleteAccount() {
  const client = useQueryClient();
  const [asking, setAsking] = useState(false);
  const query = useQuery({
    queryKey: ["account-deletion"],
    queryFn: async () => (await call(api.GET("/me/deletion"))).data,
  });
  return (
    <>
      <PageHeader title={t("Delete your account")} />
      <div className="max-w-3xl space-y-6">
        <Panel className="p-4 sm:p-6">
          <DeletionWords />
        </Panel>
        <Loaded query={query}>
          {({ hurdles }) =>
            hurdles.length > 0 ? (
              <Notice tone="warning">
                <p className="font-semibold">{t("You cannot delete it yet.")}</p>
                <ul className="list-disc pl-5">
                  {hurdles.map((one) => (
                    <li key={one.kind + one.where}>{hurdle(one)}</li>
                  ))}
                </ul>
              </Notice>
            ) : (
              <Button variant="danger" onClick={() => setAsking(true)}>
                {t("Delete your account")}
              </Button>
            )
          }
        </Loaded>
      </div>
      {asking && (
        <FormDialog
          title={t("Delete your account?")}
          schema={form}
          defaults={{ password: "" }}
          save={t("Delete the account")}
          tone="danger"
          onClose={() => {
            setAsking(false);
            // Perhaps something came in the way meanwhile.
            void client.invalidateQueries({ queryKey: ["account-deletion"] });
          }}
          onSave={async (body) => {
            await call(api.POST("/me/deletion", { body }));
            forgetDrafts();
            await clearDevice().catch(() => {});
            await forgetReminder().catch(() => {});
            leaveFor("/delete-account?done=yes");
          }}
        >
          {(fields) => (
            <>
              <p>{t("This cannot be undone. The account ends at once.")}</p>
              <Input
                form={fields}
                name="password"
                type="password"
                autoComplete="current-password"
                label={t("Password")}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}
