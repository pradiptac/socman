"use client";

import {
  useEffect,
  useId,
  useRef,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react";

import { errorMessage } from "@/lib/api/client";

const variants = {
  primary: "bg-accent text-white hover:brightness-125",
  secondary: "border border-edge bg-white text-ink hover:border-ink",
  danger: "bg-danger text-white hover:brightness-110",
  quiet: "text-accent underline decoration-1 underline-offset-4 hover:decoration-2",
};

export function Button({
  variant = "secondary",
  busy = false,
  className = "",
  children,
  ...props
}: ComponentProps<"button"> & { variant?: keyof typeof variants; busy?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      // Stays focusable while busy, so that keyboard users do not lose their place.
      aria-disabled={busy || undefined}
      onClick={busy ? (event) => event.preventDefault() : props.onClick}
      className={`inline-flex min-h-11 items-center justify-center rounded-md font-medium disabled:opacity-50 aria-disabled:cursor-wait aria-disabled:opacity-70 ${variant === "quiet" ? "px-1" : "px-4"} ${variants[variant]} ${className}`}
    >
      {children}
    </button>
  );
}

type ControlProps = {
  id: string;
  "aria-invalid": boolean;
  "aria-describedby": string | undefined;
  className: string;
};

/** Ties a label, a hint and an error to one control. */
export function Field({
  label,
  hint,
  error,
  children,
}: {
  label: string;
  hint?: string;
  error?: string;
  children: (props: ControlProps) => ReactElement;
}) {
  const id = useId();
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ");
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="block font-medium">
        {label}
      </label>
      {hint && (
        <p id={`${id}-hint`} className="text-sm text-muted">
          {hint}
        </p>
      )}
      {children({
        id,
        "aria-invalid": !!error,
        "aria-describedby": describedBy || undefined,
        className: "control",
      })}
      {error && (
        <p id={`${id}-error`} className="text-sm font-medium text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

const tones = {
  info: "border-accent bg-white",
  warning: "border-marigold bg-marigold-soft",
  error: "border-danger bg-danger-soft",
};

export function Notice({
  tone = "info",
  children,
}: {
  tone?: keyof typeof tones;
  children: ReactNode;
}) {
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={`rounded-md border-l-4 px-4 py-3 ${tones[tone]}`}
    >
      {children}
    </div>
  );
}

export function FormError({ message }: { message?: string }) {
  return message ? <Notice tone="error">{message}</Notice> : null;
}

/** Waiting, failure and content of one query, so that no screen forgets a state. */
export function Loaded<T>({
  query,
  children,
}: {
  query: { data: T | undefined; error: unknown; refetch: () => unknown };
  children: (data: T) => ReactNode;
}) {
  if (query.data !== undefined) return children(query.data);
  if (query.error) {
    return (
      <Notice tone="error">
        <p>{errorMessage(query.error)}</p>
        <Button variant="quiet" onClick={() => query.refetch()}>
          Try again
        </Button>
      </Notice>
    );
  }
  return (
    <p role="status" className="py-6 text-muted">
      Loading…
    </p>
  );
}

export function PageHeader({
  title,
  intro,
  action,
}: {
  title: string;
  intro?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <header className="mb-6 flex flex-wrap items-end justify-between gap-x-8 gap-y-4">
      <div className="max-w-prose space-y-1">
        <h1>{title}</h1>
        {intro && <p className="text-muted">{intro}</p>}
      </div>
      {action}
    </header>
  );
}

/** Mount it to open it. Closing by any route, Escape included, calls `onClose`. */
export function Dialog({
  title,
  onClose,
  children,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useEffect(() => {
    const dialog = ref.current!;
    const opener = document.activeElement;
    if (!dialog.open) dialog.showModal();
    return () => {
      dialog.close();
      if (opener instanceof HTMLElement) opener.focus();
    };
  }, []);
  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      className="m-auto w-[min(34rem,calc(100vw-2rem))] rounded-lg bg-white p-6 text-ink backdrop:bg-ink/50"
    >
      <h2 id={titleId} className="mb-4">
        {title}
      </h2>
      {children}
    </dialog>
  );
}

export function DialogActions({
  children,
  onCancel,
}: {
  children: ReactNode;
  onCancel: () => void;
}) {
  return (
    <div className="mt-6 flex flex-wrap justify-end gap-3">
      <Button onClick={onCancel}>Cancel</Button>
      {children}
    </div>
  );
}

/** Asks before an action with consequences for other people. */
export function ConfirmDialog({
  title,
  confirm,
  tone = "danger",
  children,
  mutation,
  onClose,
}: {
  title: string;
  confirm: string;
  tone?: "danger" | "primary";
  children: ReactNode;
  mutation: { mutate: () => void; isPending: boolean; error: unknown };
  onClose: () => void;
}) {
  return (
    <Dialog title={title} onClose={onClose}>
      <div className="space-y-4">
        {children}
        {mutation.error ? <FormError message={errorMessage(mutation.error)} /> : null}
      </div>
      <DialogActions onCancel={onClose}>
        <Button variant={tone} busy={mutation.isPending} onClick={() => mutation.mutate()}>
          {confirm}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

export function LoadMore({
  query,
  words = "Show older entries",
}: {
  words?: string;
  query: { hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => unknown };
}) {
  if (!query.hasNextPage) return null;
  return (
    <div className="border-t border-line p-3">
      <Button variant="quiet" busy={query.isFetchingNextPage} onClick={() => query.fetchNextPage()}>
        {words}
      </Button>
    </div>
  );
}

export function Panel({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <section className={`rounded-lg border border-line bg-white ${className}`}>{children}</section>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="px-4 py-8 text-muted">{children}</p>;
}

/** A heading with its own action, for screens with several parts. */
export function Section({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section aria-labelledby={id}>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <h2 id={id}>{title}</h2>
        {action && <div className="flex flex-wrap gap-3">{action}</div>}
      </div>
      {children}
    </section>
  );
}

export function Badge({
  attention = false,
  children,
}: {
  attention?: boolean;
  children: ReactNode;
}) {
  return (
    <span
      className={`inline-block rounded px-2 py-0.5 text-sm font-medium ${attention ? "bg-marigold-soft" : "bg-wall"}`}
    >
      {children}
    </span>
  );
}

/** Text as someone typed it, with its line breaks. */
export function Prose({ children }: { children: string }) {
  return <p className="max-w-prose break-words whitespace-pre-line">{children}</p>;
}

export function Facts({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="flex flex-wrap gap-x-10 gap-y-3 [&_dd]:font-medium [&_dt]:text-sm [&_dt]:text-muted">
      {items.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}
