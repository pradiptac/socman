"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation } from "@tanstack/react-query";
import { useId, type ComponentProps, type ReactNode } from "react";
import {
  useForm,
  type DefaultValues,
  type FieldValues,
  type Path,
  type Resolver,
  type UseFormReturn,
} from "react-hook-form";
import { z } from "zod";

import {
  Button,
  ConfirmDialog,
  Dialog,
  DialogActions,
  Field,
  FormError,
  Notice,
} from "@/components/ui";
import { showErrors, text, useIdempotencyKey } from "@/lib/forms";
import { t } from "@/lib/language";

type Shape = z.ZodType<FieldValues, FieldValues>;
// The third type is what the schema turns the fields into. The inputs below only need the first.
export type Form<T extends FieldValues> = Pick<
  UseFormReturn<T>,
  "register" | "formState" | "getFieldState" | "control" | "setValue" | "watch"
>;

/** A form in a dialog. `onSave` sends it and reports success itself; what it throws is shown here. */
export function FormDialog<S extends Shape>({
  title,
  schema,
  defaults,
  save,
  tone = "primary",
  onSave,
  onClose,
  children,
}: {
  title: string;
  schema: S;
  defaults: z.input<S>;
  save: string;
  tone?: "primary" | "danger";
  /** `key` is the idempotency key of these values. */
  onSave: (values: z.output<S>, key: string) => Promise<unknown>;
  onClose: () => void;
  children: (form: Form<z.input<S>>) => ReactNode;
}) {
  const key = useIdempotencyKey();
  const form = useForm<z.input<S>, unknown, z.output<S>>({
    resolver: zodResolver(schema) as unknown as Resolver<z.input<S>, unknown, z.output<S>>,
    defaultValues: defaults as DefaultValues<z.input<S>>,
  });
  const { errors, isSubmitting } = form.formState;
  const submit = form.handleSubmit(async (values) => {
    try {
      await onSave(values, key(values));
    } catch (error) {
      showErrors(error, form.setError, Object.keys(defaults) as Path<z.input<S>>[]);
    }
  });
  return (
    <Dialog title={title} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={errors.root?.message} />
        {children(form as unknown as Form<z.input<S>>)}
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant={tone} busy={isSubmitting}>
            {save}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

type Common<T extends FieldValues> = {
  form: Form<T>;
  name: Path<T>;
  label: string;
  hint?: string;
};

const problem = <T extends FieldValues>(form: Form<T>, name: Path<T>) =>
  form.getFieldState(name, form.formState).error?.message;

export function Input<T extends FieldValues>({
  form,
  name,
  label,
  hint,
  ...rest
}: Common<T> & Omit<ComponentProps<"input">, "form" | "name">) {
  return (
    <Field label={label} hint={hint} error={problem(form, name)}>
      {(props) => <input autoComplete="off" {...rest} {...props} {...form.register(name)} />}
    </Field>
  );
}

export function TextArea<T extends FieldValues>({
  form,
  name,
  label,
  hint,
  rows = 6,
}: Common<T> & { rows?: number }) {
  return (
    <Field label={label} hint={hint} error={problem(form, name)}>
      {(props) => <textarea rows={rows} {...props} {...form.register(name)} />}
    </Field>
  );
}

export function Select<T extends FieldValues>({
  form,
  name,
  label,
  hint,
  options,
  empty,
  onPick,
}: Common<T> & {
  /** Value and words, in the order shown. */
  options: [string, string][];
  /** What an empty choice is called. Without it there is none. */
  empty?: string;
  /** For a choice on which other fields depend. */
  onPick?: (value: string) => void;
}) {
  return (
    <Field label={label} hint={hint} error={problem(form, name)}>
      {(props) => (
        <select
          {...props}
          {...form.register(name, { onChange: (event) => onPick?.(event.target.value) })}
        >
          {empty !== undefined && <option value="">{empty}</option>}
          {options.map(([value, words]) => (
            <option key={value} value={value}>
              {words}
            </option>
          ))}
        </select>
      )}
    </Field>
  );
}

/** Several of a few things. The field holds the values of those that are ticked. */
export function Checks<T extends FieldValues>({
  form,
  name,
  label,
  hint,
  options,
}: Common<T> & { options: [string, string][] }) {
  const error = problem(form, name);
  return (
    <fieldset className="space-y-1">
      <legend className="font-medium">{label}</legend>
      {hint && <p className="text-sm text-muted-foreground">{hint}</p>}
      <div className="flex flex-wrap gap-x-6">
        {options.map(([value, words]) => (
          <label key={value} className="flex min-h-11 items-center gap-2">
            <input type="checkbox" value={value} className="size-5" {...form.register(name)} />
            {words}
          </label>
        ))}
      </div>
      {error && <p className="text-sm font-medium text-destructive">{error}</p>}
    </fieldset>
  );
}

/** One thing that is so or not. */
export function Tick<T extends FieldValues>({ form, name, label, hint }: Common<T>) {
  const error = problem(form, name);
  const id = useId();
  return (
    <div>
      <label className="flex items-start gap-3 py-1.5">
        <input
          type="checkbox"
          className="mt-0.5 size-5 shrink-0 accent-primary"
          aria-invalid={!!error}
          aria-describedby={error ? `${id}-error` : hint ? `${id}-hint` : undefined}
          {...form.register(name)}
        />
        <span>{label}</span>
      </label>
      {hint && (
        <p id={`${id}-hint`} className="ml-8 text-sm text-muted-foreground">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} className="ml-8 text-sm font-medium text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

/** For an action that needs an explanation, which the people concerned can read. */
export function ReasonDialog({
  title,
  confirm,
  children,
  onSave,
  onClose,
}: {
  title: string;
  confirm: string;
  children?: ReactNode;
  onSave: (reason: string) => Promise<unknown>;
  onClose: () => void;
}) {
  return (
    <FormDialog
      title={title}
      schema={reasonForm}
      defaults={{ reason: "" }}
      save={confirm}
      tone="danger"
      onSave={({ reason }) => onSave(reason)}
      onClose={onClose}
    >
      {(form) => (
        <>
          {children}
          <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}
const reasonForm = z.object({ reason: text(500) });

/** Asks once and then acts. */
export function ActionDialog({
  onSave,
  ...dialog
}: Omit<ComponentProps<typeof ConfirmDialog>, "mutation"> & { onSave: () => Promise<unknown> }) {
  const mutation = useMutation({ mutationFn: onSave });
  return <ConfirmDialog {...dialog} mutation={mutation} />;
}

export function Done({ message }: { message?: string }) {
  if (!message) return null;
  return (
    <div className="mb-6">
      <Notice tone="done">{message}</Notice>
    </div>
  );
}
