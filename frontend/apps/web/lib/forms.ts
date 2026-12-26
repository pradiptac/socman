import { useRef } from "react";
import type { FieldValues, Path, UseFormSetError } from "react-hook-form";
import { z } from "zod";

import { ApiError, errorMessage } from "@/lib/api/client";
import { decimals } from "@/lib/format";
import { say, t, type Rule } from "@/lib/language";

/** Shows each server error at its field. What belongs to no visible field goes to the top of the form. */
export function showErrors<T extends FieldValues>(
  error: unknown,
  setError: UseFormSetError<T>,
  fields: readonly Path<T>[],
) {
  const details = error instanceof ApiError ? error.details : [];
  const known = details.filter((d) => fields.includes(d.field as Path<T>));
  known.forEach((d, i) =>
    setError(d.field as Path<T>, { message: d.message }, { shouldFocus: i === 0 }),
  );
  const rest = details.filter((d) => !known.includes(d)).map((d) => d.message);
  if (rest.length) setError("root", { message: rest.join(" ") });
  else if (!known.length) setError("root", { message: errorMessage(error) });
}

/** The same content sent again gets the same key, so a retry after a lost answer creates nothing twice. */
export function useIdempotencyKey() {
  const last = useRef({ content: "", key: "" });
  return (body: unknown) => {
    const content = JSON.stringify(body);
    if (content !== last.current.content) last.current = { content, key: crypto.randomUUID() };
    return last.current.key;
  };
}

// The same rules as backend/internal/platform/validate. The server has the last word.
export const text = (max: number) =>
  z.string().trim().min(1, t("This is required.")).max(max, t("This is too long."));
export const email = z
  .string()
  .trim()
  .pipe(z.email(say("Enter a valid email address.")));
export const code = z
  .string()
  .trim()
  .regex(
    /^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$/,
    say("Use 3 to 50 lowercase letters, numbers or hyphens."),
  );
export const currency = z
  .string()
  .trim()
  .regex(/^[A-Z]{3}$/, say("Use a three-letter currency code, such as INR."));
export const jurisdiction = z
  .string()
  .trim()
  .regex(/^[A-Z]{2}(-[A-Z0-9]{1,3})?$/, say("Use a country or region code, such as IN-KA."));
export const newPassword = z
  .string()
  .min(12, say("Use at least 12 characters."))
  .max(128, say("Use at most 128 characters."));
/** An empty field is sent as null. */
export const optionalText = (max: number) =>
  z
    .string()
    .trim()
    .max(max, t("This is too long."))
    .transform((value) => value || null);
export const optionalEmail = z.union([z.literal("").transform(() => null), email]);
export const day = z.string().min(1, say("Choose a date."));
export const optionalDay = z.string().transform((value) => value || null);
export const chosen = (message: string | Rule) => z.string().min(1, message);

export const headcount = z
  .string()
  .trim()
  .regex(/^\d+$/, say("Enter a number from 1 to 50."))
  .transform(Number)
  .refine((count) => count >= 1 && count <= 50, say("Enter a number from 1 to 50."));
export const wholeNumber = (max: number) =>
  z
    .string()
    .trim()
    .regex(/^\d+$/, t("Enter a number from 0 to {max}.", { max }))
    .transform(Number)
    .refine((count) => count <= max, t("Enter a number from 0 to {max}.", { max }));
/** A month field holds "2026-04". The API wants its first day. */
export const month = z
  .string()
  .regex(/^\d{4}-\d{2}$/, say("Choose a month."))
  .transform((value) => `${value}-01`);
export const optionalMonth = z.string().transform((value) => (value ? `${value}-01` : null));

/**
 * An amount of money in the smallest unit of its currency, worked out on the digits so that nothing is
 * rounded. "1,250.5" becomes 125050. An empty field becomes null.
 */
export function minorUnits(typed: string, currency: string): number | null | undefined {
  const plain = typed.replace(/[\s,]/g, "");
  if (!plain) return null;
  const [, whole, part = ""] = plain.match(/^(\d{1,12})(?:\.(\d+))?$/) ?? [];
  if (!whole || part.length > decimals(currency)) return undefined;
  return Number(whole + part.padEnd(decimals(currency), "0"));
}

export const optionalMoney = (currency: string) =>
  z.string().transform((typed, ctx) => {
    const amount = minorUnits(typed, currency);
    if (amount !== undefined) return amount;
    const example = decimals(currency) ? "1250 or 1250.50" : "1250";
    ctx.addIssue({
      code: "custom",
      message: t("Enter an amount, such as {example}.", { example }),
    });
    return z.NEVER;
  });
export const money = (currency: string) =>
  optionalMoney(currency).refine(
    (amount): amount is number => !!amount,
    t("Enter more than zero."),
  );

/** A percentage as basis points, worked out on the digits so that nothing is rounded. */
export const share = z
  .string()
  .trim()
  .regex(/^(\d{1,3}(\.\d{1,2})?)?$/, say("Enter a percentage, such as 50 or 33.33."))
  .transform((value) => {
    if (!value) return null;
    const [whole = "", part = ""] = value.split(".");
    return Number(whole + part.padEnd(2, "0"));
  })
  .refine((points) => points === null || (points >= 1 && points <= 10000), {
    error: () => t("Enter a percentage from 0.01 to 100."),
  });
