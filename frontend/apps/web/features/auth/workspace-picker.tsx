"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { Button, Loaded } from "@/components/ui";
import { t } from "@/lib/language";
import { requiredStep } from "@/lib/navigation";
import { safePath } from "@/lib/safe-path";
import { useLeave } from "./use-leave";
import { useMe } from "@/lib/session";

import { WorkspaceList } from "./workspace-list";

export function WorkspacePicker() {
  const router = useRouter();
  const query = useMe();
  const signOut = useLeave();
  const step = query.data === undefined ? undefined : requiredStep(query.data);

  useEffect(() => {
    if (step === "/login" || step === "/verify") router.replace(step);
  }, [step, router]);

  return (
    <Loaded query={query}>
      {(me) =>
        me && step !== "/verify" ? (
          <div className="space-y-5">
            <h1>{t("Choose a workspace")}</h1>
            <WorkspaceList
              onDone={() =>
                router.replace(safePath(new URLSearchParams(window.location.search).get("next")))
              }
            />
            <p>
              <Button variant="quiet" onClick={() => signOut()}>
                {t("Sign out")}
              </Button>
            </p>
          </div>
        ) : null
      }
    </Loaded>
  );
}
