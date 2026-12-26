"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Button, Field, FormError } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { email, showErrors } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { requiredStep } from "@/lib/navigation";
import { safePath } from "@/lib/safe-path";
import { startAs } from "@/lib/session";

const schema = z.object({ email, password: z.string().min(1, say("Enter your password.")) });

export function LoginForm() {
  const router = useRouter();
  const client = useQueryClient();
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(schema),
    defaultValues: { email: "", password: "" },
  });
  const { errors, isSubmitting } = formState;

  const submit = handleSubmit(async (values) => {
    try {
      const { data: me } = await call(api.POST("/auth/login", { body: values }));
      startAs(client, me);
      const next = safePath(new URLSearchParams(window.location.search).get("next"));
      const step = requiredStep(me);
      router.replace(step ? `${step}?next=${encodeURIComponent(next)}` : next);
    } catch (error) {
      showErrors(error, setError, ["email", "password"]);
    }
  });

  return (
    <form onSubmit={submit} noValidate className="space-y-5">
      <h1>{t("Sign in")}</h1>
      <FormError message={errors.root?.message} />
      <Field label={t("Email")} error={errors.email?.message}>
        {(props) => (
          <input type="email" autoComplete="username" {...props} {...register("email")} />
        )}
      </Field>
      <Field label={t("Password")} error={errors.password?.message}>
        {(props) => (
          <input
            type="password"
            autoComplete="current-password"
            {...props}
            {...register("password")}
          />
        )}
      </Field>
      <Button type="submit" variant="primary" busy={isSubmitting} className="w-full">
        {t("Sign in")}
      </Button>
      <p>
        <Link href="/forgot-password" className="link">
          {t("Forgot your password?")}
        </Link>
      </p>
    </form>
  );
}
