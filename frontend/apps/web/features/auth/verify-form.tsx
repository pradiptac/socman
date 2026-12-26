"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Button, Field, FormError, Loaded } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { showErrors } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { requiredStep } from "@/lib/navigation";
import { safePath } from "@/lib/safe-path";
import { useLeave } from "./use-leave";
import { startAs, useMe } from "@/lib/session";

const schema = z.object({ code: z.string().trim().min(1, say("Enter a code.")) });

export function VerifyForm() {
  const router = useRouter();
  const client = useQueryClient();
  const query = useMe();
  const signOut = useLeave();
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(schema),
    defaultValues: { code: "" },
  });
  const { errors, isSubmitting } = formState;

  const me = query.data;
  useEffect(() => {
    if (me === undefined) return;
    const step = requiredStep(me);
    if (step === "/verify") return;
    const next = safePath(new URLSearchParams(window.location.search).get("next"));
    router.replace(step ? `${step}?next=${encodeURIComponent(next)}` : next);
  }, [me, router]);

  const submit = handleSubmit(async ({ code }) => {
    try {
      await call(api.POST("/auth/mfa/verify", { body: { code } }));
      startAs(client, (await call(api.GET("/me"))).data);
    } catch (error) {
      showErrors(error, setError, ["code"]);
    }
  });

  return (
    <Loaded query={query}>
      {() => (
        <form onSubmit={submit} noValidate className="space-y-5">
          <h1>{t("Enter your code")}</h1>
          <FormError message={errors.root?.message} />
          <Field
            label={t("Code")}
            hint={t("The six digits in your authenticator app, or one of your recovery codes.")}
            error={errors.code?.message}
          >
            {(props) => (
              <input autoFocus autoComplete="one-time-code" {...props} {...register("code")} />
            )}
          </Field>
          <Button type="submit" variant="primary" busy={isSubmitting} className="w-full">
            {t("Continue")}
          </Button>
          <p className="text-muted-foreground">
            {t(
              "Lost your phone and your recovery codes? Ask CommunityOS support. Two of our staff check who you are before they let you in.",
            )}
          </p>
          <p>
            <Button variant="quiet" onClick={() => signOut()}>
              {t("Sign in as someone else")}
            </Button>
          </p>
        </form>
      )}
    </Loaded>
  );
}
