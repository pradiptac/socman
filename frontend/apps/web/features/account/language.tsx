"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { Button, FormError, PageHeader, Panel } from "@/components/ui";
import { api, call, errorMessage, type Me } from "@/lib/api/client";
import { changeTo, language, languages, t, type Language } from "@/lib/language";
import { meKey, useCurrent } from "@/lib/session";

const all = Object.entries(languages) as [Language, string][];
const save = (wanted: Language | null) =>
  call(api.PUT("/me/language", { body: { language: wanted } }));

/** What someone picked before signing in, until the shell has seen it. */
const picked = "communityos-language";

/** For the pages before the shell, which nobody has to be signed in for. */
export function LanguageLinks() {
  return (
    <nav aria-label={t("Language")} className="mt-8 border-t border-border pt-4">
      <ul className="flex flex-wrap gap-x-5">
        {all.map(([code, name]) => (
          <li key={code}>
            <Button
              variant="quiet"
              lang={code}
              aria-pressed={code === language()}
              className="aria-pressed:text-foreground aria-pressed:no-underline"
              onClick={() => {
                sessionStorage.setItem(picked, code);
                changeTo(code);
              }}
            >
              {name}
            </Button>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/**
 * Whether the screens are in the language of the account. If not, the page loads again in it. What someone
 * picked before signing in becomes theirs, unless they chose another one earlier.
 */
export function useOwnLanguage(me: Me | null | undefined): boolean {
  const theirs = me?.language;
  const chose = !!me?.own_language;
  const client = useQueryClient();
  useEffect(() => {
    if (!theirs) return;
    const early = sessionStorage.getItem(picked);
    sessionStorage.removeItem(picked);
    if (theirs === language()) return;
    if (early !== language() || chose) return changeTo(theirs);
    save(early).then(
      () => client.invalidateQueries({ queryKey: meKey }),
      () => changeTo(theirs),
    );
  }, [theirs, chose, client]);
  return !theirs || theirs === language();
}

export function ChooseLanguage() {
  const { me } = useCurrent();
  const change = useMutation({
    mutationFn: save,
    // The answer tells what the society has, so the shell finds the language after a new start.
    onSuccess: (_, wanted) => (wanted ? changeTo(wanted) : location.reload()),
  });
  return (
    <>
      <PageHeader
        title={t("Language")}
        intro={t("The language of your screens and of the messages you get.")}
      />
      {change.error && <FormError message={errorMessage(change.error)} />}
      <Panel className="max-w-xl">
        <fieldset disabled={change.isPending} className="divide-y divide-border">
          <legend className="sr-only">{t("Language")}</legend>
          {all.map(([code, name]) => (
            <Choice
              key={code}
              lang={code}
              name={name}
              checked={me.own_language === code}
              onChoose={() => change.mutate(code)}
            />
          ))}
          {me.context.kind === "society" && (
            <Choice
              name={t("The one of the society")}
              checked={!me.own_language}
              onChoose={() => change.mutate(null)}
            />
          )}
        </fieldset>
      </Panel>
      <p className="mt-4 max-w-prose text-muted-foreground">
        {t(
          "Everything for residents, guards and technicians is in all four languages. The screens of the office and the accounts are in English and Hindi. What people write shows as they wrote it.",
        )}
      </p>
    </>
  );
}

function Choice({
  name,
  lang,
  checked,
  onChoose,
}: {
  name: string;
  lang?: Language;
  checked: boolean;
  onChoose: () => void;
}) {
  return (
    <label className="flex min-h-12 items-center gap-3 px-4 py-2 font-medium" lang={lang}>
      <input
        type="radio"
        name="language"
        className="size-5 accent-primary"
        checked={checked}
        onChange={onChoose}
      />
      {name}
    </label>
  );
}
