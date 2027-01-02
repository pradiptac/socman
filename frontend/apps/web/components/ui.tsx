"use client";

import { cva, type VariantProps } from "class-variance-authority";
import { CircleAlert, CircleCheck, Inbox, Info, LoaderCircle, TriangleAlert } from "lucide-react";
import {
  useEffect,
  useId,
  useRef,
  type ComponentProps,
  type MouseEvent,
  type ReactElement,
  type ReactNode,
} from "react";

import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/cn";
import { t } from "@/lib/language";

const button = cva(
  "inline-flex min-h-11 items-center justify-center gap-2 rounded-lg font-medium transition-[background-color,border-color,filter,scale] active:scale-[0.98] disabled:opacity-50 aria-disabled:cursor-wait aria-disabled:opacity-70 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4.5",
  {
    variants: {
      variant: {
        primary: "bg-primary px-4 text-primary-foreground shadow-xs hover:bg-primary-deep",
        secondary:
          "border border-input bg-card px-4 text-foreground shadow-xs hover:border-foreground hover:bg-accent",
        danger: "bg-destructive px-4 text-white shadow-xs hover:brightness-110",
        quiet:
          "px-1 text-link underline decoration-link/35 decoration-1 underline-offset-4 hover:decoration-current hover:decoration-2",
      },
    },
    defaultVariants: { variant: "secondary" },
  },
);

type Variant = NonNullable<VariantProps<typeof button>["variant"]>;

/** The look of a button, for links that stand among buttons. */
export const buttonLook = (variant: Variant, className = "") => cn(button({ variant }), className);

export function Button({
  variant,
  busy = false,
  className = "",
  children,
  ...props
}: ComponentProps<"button"> & { variant?: Variant; busy?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      // Stays focusable while busy, so that keyboard users do not lose their place.
      aria-disabled={busy || undefined}
      onClick={busy ? (event) => event.preventDefault() : props.onClick}
      className={cn(button({ variant }), className)}
    >
      {busy && <LoaderCircle aria-hidden className="motion-safe:animate-spin" />}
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
        <p id={`${id}-hint`} className="text-sm text-muted-foreground">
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
        <p id={`${id}-error`} className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

const tones = {
  info: { look: "border-primary/25 bg-primary-soft", Icon: Info, mark: "text-primary" },
  done: { look: "border-primary/25 bg-primary-soft", Icon: CircleCheck, mark: "text-primary" },
  warning: { look: "border-warning bg-warning-soft", Icon: TriangleAlert, mark: "" },
  error: {
    look: "border-destructive/40 bg-destructive-soft",
    Icon: CircleAlert,
    mark: "text-destructive",
  },
};

export function Notice({
  tone = "info",
  children,
}: {
  tone?: keyof typeof tones;
  children: ReactNode;
}) {
  const { look, Icon, mark } = tones[tone];
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={cn("flex gap-3 rounded-lg border px-4 py-3", look)}
    >
      <Icon aria-hidden className={cn("mt-0.5 size-5 shrink-0", mark)} />
      <div className="min-w-0 flex-1">{children}</div>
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
          {t("Try again")}
        </Button>
      </Notice>
    );
  }
  return (
    <div role="status" className="space-y-3 py-4">
      <span className="sr-only">{t("Loading…")}</span>
      <div className="bone h-5 w-2/5" />
      <div className="bone h-5 w-4/5" />
      <div className="bone h-5 w-3/5" />
    </div>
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
        {intro && <p className="text-muted-foreground">{intro}</p>}
      </div>
      {action}
    </header>
  );
}

/** Mount it to open it. Closing by any route, Escape included, calls `onClose`. */
export function Dialog({
  title,
  onClose,
  light = false,
  children,
}: {
  title: string;
  onClose: () => void;
  /** There is nothing to lose in it, so a press beside it closes it as well. */
  light?: boolean;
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
      onClick={(event) =>
        light && event.target === event.currentTarget && beside(event) && onClose()
      }
      // On a phone it comes up from below, where the thumb is.
      className="m-auto w-[min(34rem,calc(100vw-2rem))] rounded-xl bg-popover p-6 text-popover-foreground shadow-lg backdrop:bg-foreground/50 max-sm:mb-0 max-sm:max-h-[92dvh] max-sm:w-full max-sm:max-w-none max-sm:rounded-b-none max-sm:p-5 max-sm:pb-8"
    >
      <h2 id={titleId} className="mb-4">
        {title}
      </h2>
      {children}
    </dialog>
  );
}

/** The dark part around a dialog belongs to it, and so does its own margin. */
function beside({ currentTarget, clientX, clientY }: MouseEvent<HTMLDialogElement>) {
  const { left, right, top, bottom } = currentTarget.getBoundingClientRect();
  return clientX < left || clientX > right || clientY < top || clientY > bottom;
}

export function DialogActions({
  children,
  onCancel,
  cancel = t("Cancel"),
}: {
  children?: ReactNode;
  onCancel: () => void;
  cancel?: string;
}) {
  return (
    <div className="mt-6 flex flex-wrap justify-end gap-3 max-sm:[&>button]:flex-1">
      <Button onClick={onCancel}>{cancel}</Button>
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
  words = t("Show older entries"),
}: {
  words?: string;
  query: { hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => unknown };
}) {
  if (!query.hasNextPage) return null;
  return (
    <div className="border-t border-border p-3">
      <Button variant="quiet" busy={query.isFetchingNextPage} onClick={() => query.fetchNextPage()}>
        {words}
      </Button>
    </div>
  );
}

export function Panel({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <section
      className={cn(
        "rounded-xl border border-border/70 bg-card text-card-foreground shadow-sm [&>.table]:overflow-hidden [&>.table]:rounded-xl",
        className,
      )}
    >
      {children}
    </section>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-6 py-10 text-center text-muted-foreground">
      <span
        aria-hidden
        className="grid size-12 place-items-center rounded-full bg-mint-soft text-mint"
      >
        <Inbox className="size-5" />
      </span>
      <p className="max-w-prose text-balance">{children}</p>
    </div>
  );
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
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-sm leading-5 font-medium whitespace-nowrap before:size-1.5 before:shrink-0 before:rounded-full",
        attention
          ? "border-warning bg-warning-soft before:bg-warning before:ring-1 before:ring-foreground/40"
          : "border-border bg-muted before:bg-muted-foreground/60",
      )}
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
    <dl className="flex flex-wrap gap-x-10 gap-y-3 [&_dd]:font-medium [&_dt]:text-sm [&_dt]:text-muted-foreground">
      {items.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}
