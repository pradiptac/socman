"use client";

import { Download } from "lucide-react";
import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Button } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { say, t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

const form = z.object({ password: z.string().min(1, say("Enter your password.")) });

/** One file with what is stored about the person who is signed in. */
export function MyData() {
  const { open, done, show, close, finish } = useDialogs<{ name: "copy" }>();
  return (
    <div className="mt-4">
      <Done message={done} />
      <Button onClick={() => show({ name: "copy" })}>
        <Download aria-hidden />
        {t("Download a copy of your data")}
      </Button>
      {open && (
        <FormDialog
          title={t("Download a copy of your data")}
          schema={form}
          defaults={{ password: "" }}
          save={t("Download")}
          onClose={close}
          onSave={async (body) => {
            const { data } = await call(api.POST("/me/data", { body }));
            await finish(t("The file is on its way. Open it with your browser."));
            window.location.assign(data.url);
          }}
        >
          {(fields) => (
            <>
              <p>
                {t(
                  "You get one file with what this application has stored about you, at every society where you are known. It names no other people. Keep it where nobody else finds it.",
                )}
              </p>
              <Input
                form={fields}
                name="password"
                type="password"
                autoComplete="current-password"
                label={t("Your password")}
              />
            </>
          )}
        </FormDialog>
      )}
    </div>
  );
}
