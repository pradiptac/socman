"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Input, Select, type Form } from "@/components/forms";
import { Button, FormError, Loaded, Notice } from "@/components/ui";
import { visitPurposes } from "@/features/gate/words";
import { api, call } from "@/lib/api/client";
import { headcount, optionalText, showErrors, text } from "@/lib/forms";
import { t } from "@/lib/language";

import { isToken, useFragment } from "./fragment";

const purposes = ["guest", "delivery", "service", "other"] as const;
const askForm = z.object({
  home: text(40),
  visitor_name: text(120),
  purpose: z.enum(purposes),
  party_size: headcount,
  phone: optionalText(30),
  registration: optionalText(20),
});
const fields = ["home", "visitor_name", "purpose", "party_size", "phone", "registration"] as const;

/** What a visitor sees who scanned the code at a gate. It never tells whether there is such a home. */
export function AskPage() {
  const token = useFragment();
  if (token === null) return null;
  if (!isToken(token)) {
    return (
      <Notice tone="error">
        {t("This code is not complete. Scan it again, or ask the guard.")}
      </Notice>
    );
  }
  return <Ask key={token} token={token} />;
}

function Ask({ token }: { token: string }) {
  const place = useQuery({
    queryKey: ["gate-ask", token],
    retry: false,
    queryFn: async () => (await call(api.POST("/gate-asks/look", { body: { token } }))).data,
  });
  const form = useForm<z.input<typeof askForm>, unknown, z.output<typeof askForm>>({
    resolver: zodResolver(askForm),
    defaultValues: {
      home: "",
      visitor_name: "",
      purpose: "guest",
      party_size: "1",
      phone: "",
      registration: "",
    },
  });
  // The inputs need only what is typed, not what the schema turns it into.
  const inputs = form as unknown as Form<z.input<typeof askForm>>;
  const { errors, isSubmitting, isSubmitSuccessful } = form.formState;
  const submit = form.handleSubmit(async (values) => {
    try {
      await call(api.POST("/gate-asks", { body: { token, ...values } }));
    } catch (error) {
      showErrors(error, form.setError, fields);
    }
  });
  return (
    <Loaded query={place}>
      {(at) =>
        isSubmitSuccessful ? (
          <div role="status" className="space-y-4">
            <h1>{t("Now go to the guard")}</h1>
            <p>
              {t(
                "If the number is right, the home is being asked. The guard sees the answer and tells you. Wait at the gate until then.",
              )}
            </p>
            <Button onClick={() => form.reset()}>{t("Ask another home")}</Button>
          </div>
        ) : (
          <form onSubmit={submit} noValidate className="space-y-5">
            <div>
              <h1>{at.society_name}</h1>
              <p className="text-lg">{at.gate_name}</p>
            </div>
            <p>
              {t(
                "Ask a home whether you may come in. The home has to agree, and the guard decides.",
              )}
            </p>
            <FormError message={errors.root?.message} />
            <Input form={inputs} name="visitor_name" autoComplete="name" label={t("Your name")} />
            <Input
              form={inputs}
              name="home"
              autoComplete="off"
              label={t("Number of the home")}
              hint={t("As you know it, such as A-101.")}
            />
            <Select
              form={inputs}
              name="purpose"
              label={t("Why you are here")}
              options={purposes.map((purpose) => [purpose, visitPurposes[purpose]])}
            />
            <Input
              form={inputs}
              name="party_size"
              inputMode="numeric"
              label={t("How many people you are")}
            />
            <Input
              form={inputs}
              name="phone"
              type="tel"
              autoComplete="tel"
              label={t("Your phone number (optional)")}
            />
            <Input
              form={inputs}
              name="registration"
              autoComplete="off"
              label={t("Number of your vehicle (optional)")}
            />
            <p className="text-sm text-muted-foreground">
              {t("The home and the guards of this society see what you enter here.")}
            </p>
            <Button type="submit" variant="primary" busy={isSubmitting} className="w-full">
              {t("Ask the home")}
            </Button>
          </form>
        )
      }
    </Loaded>
  );
}
