"use client";

import { ActionDialog, Done } from "@/components/forms";
import { SocietyLogo } from "@/components/society-logo";
import { Button, Section } from "@/components/ui";
import { FileDialog } from "@/components/file-dialog";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

/** For the society that is open now. The logo then stands above its screens, and on its letters and bills. */
export function LogoOfSociety() {
  const { me, societyId, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "set" | "remove" }>();
  const params = { path: { societyId } };
  const { logo_id } = me.context;
  const edits = may("society.settings.manage");
  return (
    <Section title={t("Logo")}>
      <Done message={done} />
      <p className="mb-4 max-w-prose text-muted-foreground">
        {t(
          "It stands above every screen of the society, on its letters, and on its bills unless these have a logo of their own.",
        )}
      </p>
      <div className="flex flex-wrap items-center gap-6">
        {logo_id ? (
          <SocietyLogo
            society={{ id: societyId, logo_id }}
            className="max-h-24 max-w-56 object-contain"
          />
        ) : (
          <p>{t("There is no logo yet.")}</p>
        )}
        {edits && (
          <div className="flex flex-wrap gap-3">
            <Button onClick={() => show({ name: "set" })}>
              {logo_id ? t("Change the logo") : t("Add a logo")}
            </Button>
            {logo_id && (
              <Button variant="quiet" onClick={() => show({ name: "remove" })}>
                {t("Remove the logo")}
              </Button>
            )}
          </div>
        )}
      </div>
      {open?.name === "set" && (
        <FileDialog
          title={t("Logo of the society")}
          save={t("Use this logo")}
          kind="photo"
          onClose={close}
          onSend={async (form) => {
            await call(
              api.PUT("/societies/{societyId}/logo", {
                params,
                body: { file: "" }, // The type describes a file as text. The form is what is sent.
                bodySerializer: () => form,
              }),
            );
            await finish(t("The logo was saved. Everybody sees it from now on."));
          }}
        />
      )}
      {open?.name === "remove" && (
        <ActionDialog
          title={t("Remove the logo?")}
          confirm={t("Remove")}
          onClose={close}
          onSave={async () => {
            await call(api.DELETE("/societies/{societyId}/logo", { params }));
            await finish(t("The logo was removed."));
          }}
        >
          <p>{t("Screens, letters and bills then show only the name.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}
