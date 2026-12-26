"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Button, Field, FormError, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { showErrors } from "@/lib/forms";
import { say, t, tx } from "@/lib/language";
import { startAs, useCurrent } from "@/lib/session";

type Step =
  | { name: "status" }
  | { name: "password" }
  | { name: "scan"; secret: string; uri: string }
  | { name: "codes"; codes: string[] };

export function TwoStep() {
  const { me } = useCurrent();
  const [step, setStep] = useState<Step>({ name: "status" });
  const cancel = () => setStep({ name: "status" });
  return (
    <section aria-labelledby="two-step">
      <h2 id="two-step" className="mb-3">
        {t("Two-step verification")}
      </h2>
      <Panel className="p-6">
        {step.name === "status" && (
          <div className="max-w-prose space-y-4">
            <p>
              {me.mfa.enrolled
                ? t("On. You enter a code from your authenticator app each time you sign in.")
                : t(
                    "Off. When it is on, signing in also needs a code from an app on your phone, so a stolen password is not enough.",
                  )}
            </p>
            {me.mfa.needed && !me.mfa.enrolled && (
              <p className="font-medium">{t("Your role works only after you turn this on.")}</p>
            )}
            <Button
              variant={me.mfa.enrolled ? "secondary" : "primary"}
              onClick={() => setStep({ name: "password" })}
            >
              {me.mfa.enrolled ? t("Move to another app") : t("Turn on")}
            </Button>
          </div>
        )}
        {step.name === "password" && <ConfirmPassword onCancel={cancel} onDone={setStep} />}
        {step.name === "scan" && (
          <Scan secret={step.secret} uri={step.uri} onCancel={cancel} onDone={setStep} />
        )}
        {step.name === "codes" && <RecoveryCodes codes={step.codes} onDone={cancel} />}
      </Panel>
    </section>
  );
}

const passwordForm = z.object({ password: z.string().min(1, say("Enter your password.")) });

function ConfirmPassword({
  onCancel,
  onDone,
}: {
  onCancel: () => void;
  onDone: (step: Step) => void;
}) {
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(passwordForm),
    defaultValues: { password: "" },
  });
  const { errors, isSubmitting } = formState;
  const submit = handleSubmit(async (body) => {
    try {
      const { data } = await call(api.POST("/auth/mfa/enrol", { body }));
      onDone({ name: "scan", secret: data.secret, uri: data.otpauth_uri });
    } catch (error) {
      showErrors(error, setError, ["password"]);
    }
  });
  return (
    <form onSubmit={submit} noValidate className="max-w-sm space-y-4">
      <FormError message={errors.root?.message} />
      <Field
        label={t("Password")}
        hint={t("Confirms that it is you changing this.")}
        error={errors.password?.message}
      >
        {(props) => (
          <input
            type="password"
            autoFocus
            autoComplete="current-password"
            {...props}
            {...register("password")}
          />
        )}
      </Field>
      <div className="flex gap-3">
        <Button type="submit" variant="primary" busy={isSubmitting}>
          {t("Continue")}
        </Button>
        <Button onClick={onCancel}>{t("Cancel")}</Button>
      </div>
    </form>
  );
}

const codeForm = z.object({
  code: z
    .string()
    .transform((v) => v.replace(/\s/g, ""))
    .pipe(z.string().regex(/^\d{6}$/, say("Enter the six digits."))),
});

function Scan({
  secret,
  uri,
  onCancel,
  onDone,
}: {
  secret: string;
  uri: string;
  onCancel: () => void;
  onDone: (step: Step) => void;
}) {
  const client = useQueryClient();
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(codeForm),
    defaultValues: { code: "" },
  });
  const { errors, isSubmitting } = formState;
  const submit = handleSubmit(async (body) => {
    try {
      const { data } = await call(api.POST("/auth/mfa/verify", { body }));
      onDone({ name: "codes", codes: data.recovery_codes });
      // The person's roles count from now on.
      startAs(client, (await call(api.GET("/me"))).data);
    } catch (error) {
      showErrors(error, setError, ["code"]);
    }
  });
  return (
    <form onSubmit={submit} noValidate className="flex flex-wrap gap-8">
      <QRCodeSVG
        value={uri}
        size={192}
        marginSize={2}
        title={t("QR code for your authenticator app")}
        className="shrink-0 rounded-md border border-border"
      />
      <div className="min-w-0 flex-1 basis-72 space-y-4">
        <p>
          {tx(
            "Scan this with an authenticator app, such as Google Authenticator, Microsoft Authenticator or 1Password. On this phone, <1>open it in the app</1> or type this key:",
            {},
            {
              1: (inner) => (
                <a href={uri} className="link">
                  {inner}
                </a>
              ),
            },
          )}
        </p>
        <p className="font-semibold tracking-wide break-all select-all">
          {secret.replace(/(.{4})(?=.)/g, "$1 ")}
        </p>
        <FormError message={errors.root?.message} />
        <Field label={t("Code from the app")} error={errors.code?.message}>
          {(props) => (
            <input
              inputMode="numeric"
              autoComplete="one-time-code"
              {...props}
              {...register("code")}
            />
          )}
        </Field>
        <div className="flex gap-3">
          <Button type="submit" variant="primary" busy={isSubmitting}>
            {t("Turn on")}
          </Button>
          <Button onClick={onCancel}>{t("Cancel")}</Button>
        </div>
      </div>
    </form>
  );
}

function RecoveryCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="max-w-prose space-y-4">
      <p>
        {tx(
          "<1>Two-step verification is on. Save these recovery codes now.</1> They are not shown again. If you lose your phone, each one signs you in once.",
          {},
          { 1: (inner) => <strong className="font-semibold">{inner}</strong> },
        )}
      </p>
      <ul className="grid grid-cols-2 gap-x-8 gap-y-1 font-semibold tracking-wide tabular-nums select-all">
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ul>
      <div className="flex flex-wrap items-center gap-3">
        <Button
          onClick={async () => {
            await navigator.clipboard.writeText(codes.join("\n"));
            setCopied(true);
          }}
        >
          {t("Copy codes")}
        </Button>
        <Button variant="primary" onClick={onDone}>
          {t("I have saved them")}
        </Button>
        <span role="status">{copied && t("Copied")}</span>
      </div>
    </div>
  );
}
