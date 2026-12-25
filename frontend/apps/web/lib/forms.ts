import { useRef } from "react";
import type { FieldValues, Path, UseFormSetError } from "react-hook-form";
import { z } from "zod";

import { ApiError, errorMessage } from "@/lib/api/client";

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
  z.string().trim().min(1, "This is required.").max(max, "This is too long.");
export const email = z.string().trim().pipe(z.email("Enter a valid email address."));
export const code = z
  .string()
  .trim()
  .regex(/^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$/, "Use 3 to 50 lowercase letters, numbers or hyphens.");
export const currency = z
  .string()
  .trim()
  .regex(/^[A-Z]{3}$/, "Use a three-letter currency code, such as INR.");
export const jurisdiction = z
  .string()
  .trim()
  .regex(/^[A-Z]{2}(-[A-Z0-9]{1,3})?$/, "Use a country or region code, such as IN-KA.");
export const newPassword = z
  .string()
  .min(12, "Use at least 12 characters.")
  .max(128, "Use at most 128 characters.");
