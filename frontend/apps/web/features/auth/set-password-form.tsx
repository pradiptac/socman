"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Button, Field, FormError } from "@/components/ui";
import { api, ApiError, call } from "@/lib/api/client";
import { newPassword, showErrors } from "@/lib/forms";
import { t } from "@/lib/language";
import { startAs } from "@/lib/session";

const schema = z
  .object({ password: newPassword, repeat: z.string() })
  .refine((v) => v.password === v.repeat, {
    path: ["repeat"],
    error: () => t("The two passwords are different."),
  });

/** Opened from an emailed link. The token is in the fragment, which browsers never send to a server. */
export function SetPasswordForm() {
  const client = useQueryClient();
  const [token, setToken] = useState<string>();
  const [state, setState] = useState<"form" | "done" | "expired">("form");
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(schema),
    defaultValues: { password: "", repeat: "" },
  });
  const { errors, isSubmitting } = formState;

  useEffect(() => {
    // The fragment exists only in the browser, so the first render cannot know it.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setToken(new URLSearchParams(window.location.hash.slice(1)).get("token") ?? "");
  }, []);

  const submit = handleSubmit(async ({ password }) => {
    try {
      await call(api.POST("/auth/password/reset", { body: { token: token!, password } }));
      window.history.replaceState(null, "", window.location.pathname);
      startAs(client, null); // The server has ended every session of this person.
      setState("done");
    } catch (error) {
      if (error instanceof ApiError && error.code === "LINK_EXPIRED") setState("expired");
      else showErrors(error, setError, ["password"]);
    }
  });

  if (token === undefined) return null;
  if (state === "done") {
    return (
      <div role="status" className="space-y-4">
        <h1>{t("Your password is set")}</h1>
        <p>{t("Any device that was signed in to your account has been signed out.")}</p>
        <p>
          <Link href="/login" className="link">
            {t("Sign in")}
          </Link>
        </p>
      </div>
    );
  }
  if (state === "expired" || !token) {
    return (
      <div role="alert" className="space-y-4">
        <h1>{t("This link no longer works")}</h1>
        <p>{t("Links work once and only for a limited time. Ask for a new one to continue.")}</p>
        <p>
          <Link href="/forgot-password" className="link">
            {t("Email me a new link")}
          </Link>
        </p>
      </div>
    );
  }
  return (
    <form onSubmit={submit} noValidate className="space-y-5">
      <h1>{t("Choose a password")}</h1>
      <FormError message={errors.root?.message} />
      <Field
        label={t("New password")}
        hint={t("At least 12 characters. A few unrelated words work well.")}
        error={errors.password?.message}
      >
        {(props) => (
          <input type="password" autoComplete="new-password" {...props} {...register("password")} />
        )}
      </Field>
      <Field label={t("Repeat the password")} error={errors.repeat?.message}>
        {(props) => (
          <input type="password" autoComplete="new-password" {...props} {...register("repeat")} />
        )}
      </Field>
      <Button type="submit" variant="primary" busy={isSubmitting} className="w-full">
        {t("Save password")}
      </Button>
    </form>
  );
}
