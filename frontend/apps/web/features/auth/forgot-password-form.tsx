"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Button, Field, FormError } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { email, showErrors } from "@/lib/forms";

const schema = z.object({ email });

export function ForgotPasswordForm() {
  const { register, handleSubmit, setError, getValues, formState } = useForm({
    resolver: zodResolver(schema),
    defaultValues: { email: "" },
  });
  const { errors, isSubmitting, isSubmitSuccessful } = formState;

  const submit = handleSubmit(async (values) => {
    try {
      await call(api.POST("/auth/password/forgot", { body: values }));
    } catch (error) {
      showErrors(error, setError, ["email"]);
    }
  });

  const signIn = (
    <p>
      <Link href="/login" className="link">
        Back to sign in
      </Link>
    </p>
  );

  if (isSubmitSuccessful) {
    return (
      <div role="status" className="space-y-4">
        <h1>Check your email</h1>
        <p>
          If {getValues("email")} has an account, a link to choose a new password is on its way. It
          works for one hour.
        </p>
        {signIn}
      </div>
    );
  }
  return (
    <form onSubmit={submit} noValidate className="space-y-5">
      <h1>Reset your password</h1>
      <p>We will email you a link to choose a new one.</p>
      <FormError message={errors.root?.message} />
      <Field label="Email" error={errors.email?.message}>
        {(props) => (
          <input type="email" autoComplete="username" {...props} {...register("email")} />
        )}
      </Field>
      <Button type="submit" variant="primary" busy={isSubmitting} className="w-full">
        Email me a link
      </Button>
      {signIn}
    </form>
  );
}
