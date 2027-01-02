"use client";

import { Bell, ChevronsUpDown, LayoutGrid, LogOut, X } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { Plate } from "@/components/plate";
import { Button, Dialog, FormError, Loaded, Notice, PageHeader } from "@/components/ui";
import { useOwnLanguage } from "@/features/account/language";
import { WorkspaceList } from "@/features/auth/workspace-list";
import { useLeave } from "@/features/auth/use-leave";
import { HelpButton } from "@/features/help/help";
import { AppMessages } from "@/features/messages/app";
import { useUnread } from "@/features/messages/messages";
import { ReportProblem } from "@/features/problems/report";
import { useSubscription } from "@/features/subscription/plan";
import { standing } from "@/features/subscription/words";
import { Alarms } from "@/features/safety/alarms";
import { errorMessage, type Me } from "@/lib/api/client";
import { contextKey, contextLabel, useContexts, useSwitchContext } from "@/lib/contexts";
import { navigation, requiredStep, type NavItem } from "@/lib/navigation";
import { formatDateTime } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useMe } from "@/lib/session";

import { FindScreen } from "./find-screen";
import { initials } from "./overview";
import { groupNames, groups, look, shortcuts } from "./places";

/** Lets in only people with a complete session, and shows where they are on every screen. */
export function Shell({ children }: { children: ReactNode }) {
  const router = useRouter();
  const path = usePathname();
  const query = useMe();
  const step = query.data === undefined ? undefined : requiredStep(query.data);
  const spoken = useOwnLanguage(query.data);

  useEffect(() => {
    if (!step) return;
    const here = path + window.location.search;
    router.replace(here === "/" ? step : `${step}?next=${encodeURIComponent(here)}`);
  }, [step, path, router]);

  return (
    <Loaded query={query}>
      {(me) => (me && !step && spoken ? <Frame me={me}>{children}</Frame> : null)}
    </Loaded>
  );
}

function Frame({ me, children }: { me: Me; children: ReactNode }) {
  const router = useRouter();
  const path = usePathname();
  const leave = useLeave();
  const [switching, setSwitching] = useState(false);
  const [menuAt, setMenuAt] = useState<string>(); // The menu closes by itself when the path changes.
  const menuOpen = menuAt === path;
  const { kind } = me.context;

  useEffect(() => {
    if (!menuOpen) return;
    const press = (event: KeyboardEvent) => event.key === "Escape" && setMenuAt(undefined);
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, [menuOpen]);

  const unread = useUnread();
  // Links in emails name the society they are about. The person may be working in another one.
  const wanted = useSearchParams().get("society");
  const elsewhere = wanted && wanted !== me.context.society_id ? wanted : undefined;

  // The home screen is above everything, so it does not hold the others.
  const holds = (href: string) => href !== "/" && (path === href || path.startsWith(`${href}/`));
  const current = ({ href, also = [] }: NavItem) =>
    path === href ? "page" : [href, ...also].some(holds) ? "true" : undefined;
  const items = navigation(me);
  const own: NavItem[] = [
    ...(me.permissions.includes("resident.self.view")
      ? [{ href: "/my-details", label: t("Your details") }]
      : []),
    ...(kind === "society" ? [{ href: "/emails", label: t("How messages reach you") }] : []),
    ...(me.permissions.includes("community.advert.create")
      ? [{ href: "/house-rules", label: t("House rules") }]
      : []),
    ...((kind === "society" || kind === "tenant") && !me.context.support_until
      ? [{ href: "/my-reports", label: t("Your reports") }]
      : []),
    { href: "/security", label: t("Your sign-in") },
    { href: "/language", label: t("Language") },
  ];
  const parts = groups
    .map((title) => ({
      title: groupNames()[title],
      items: items.filter((i) => (kind === "society" ? look(i).group : "") === title),
    }))
    .filter((part) => part.items.length > 0);
  const close = () => setMenuAt(undefined); // Also when a link leads to the same screen.
  const place = contextLabel(me.context);
  const entries = (part: { title: string; items: NavItem[] }) => (
    <div key={part.title}>
      {part.title && (
        <p id={`menu-${part.items[0]!.href}`} className="mb-1 px-2.5 text-sm text-muted-foreground">
          {part.title}
        </p>
      )}
      <ul
        aria-labelledby={part.title ? `menu-${part.items[0]!.href}` : undefined}
        className="max-lg:grid max-lg:grid-cols-3 max-lg:gap-2 sm:max-lg:grid-cols-5 lg:space-y-0.5"
      >
        {part.items.map((item) => {
          const { Icon } = look(item);
          const count = item.href === "/messages" ? unread : 0;
          return (
            <li key={item.href}>
              <Link
                href={item.href}
                onClick={close}
                aria-current={current(item)}
                className="relative flex rounded-lg font-medium hover:bg-accent aria-[current]:bg-linear-to-r aria-[current]:from-primary/18 aria-[current]:to-primary/8 aria-[current]:text-primary-deep max-lg:h-full max-lg:min-h-22 max-lg:flex-col max-lg:items-center max-lg:justify-center max-lg:gap-1.5 max-lg:rounded-xl max-lg:border max-lg:border-border max-lg:bg-card max-lg:p-2 max-lg:text-center max-lg:text-sm max-lg:leading-tight max-lg:aria-[current]:border-primary lg:min-h-10 lg:items-center lg:gap-3 lg:px-2.5"
              >
                <Icon
                  aria-hidden
                  className="size-6 shrink-0 text-primary lg:size-4.5 lg:text-muted-foreground lg:in-aria-[current]:text-primary-deep"
                />
                <span>{item.label}</span>
                <Count
                  of={count}
                  className="max-lg:absolute max-lg:top-2 max-lg:right-2 lg:ml-auto"
                />
              </Link>
            </li>
          );
        })}
      </ul>
    </div>
  );

  return (
    <div data-kind={kind} className="min-h-dvh lg:grid lg:grid-cols-[17rem_1fr] print:block">
      <a
        href="#content"
        className="sr-only rounded-md bg-card px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-40"
      >
        {t("Skip to content")}
      </a>

      <header
        className={`${menuOpen ? "max-lg:fixed max-lg:inset-x-0 max-lg:bottom-16" : "max-lg:sticky"} top-0 z-20 flex flex-col border-border bg-card max-lg:border-b lg:sticky lg:h-dvh lg:border-r print:hidden`}
      >
        <div className="flex items-center gap-2 px-3 py-2 lg:block lg:space-y-3 lg:p-4">
          <button
            type="button"
            onClick={() => setSwitching(true)}
            className="group flex min-w-0 flex-1 items-center gap-1.5 rounded-lg text-left lg:block lg:w-full"
          >
            <Plate
              {...place}
              logo={{ id: me.context.society_id, logo_id: me.context.logo_id }}
              className="min-w-0 group-hover:to-primary max-lg:py-1.5 text-base"
            />
            <span className="mt-1.5 flex items-center gap-1 text-sm font-medium text-muted-foreground group-hover:text-foreground lg:px-1">
              <span className="max-lg:sr-only">{t("Change workspace")}</span>
              <ChevronsUpDown aria-hidden className="size-4 shrink-0" />
            </span>
          </button>
          <div className="flex lg:hidden">
            <HelpButton compact />
            <FindScreen me={me} compact />
          </div>
        </div>

        {/* A column beside the content, or on a phone a sheet over it, above the bar at the bottom. */}
        <div
          id="menu"
          className={`${menuOpen ? "" : "max-lg:hidden"} overflow-y-auto overscroll-contain min-h-0 flex-1 max-lg:border-t max-lg:border-border max-lg:bg-background`}
        >
          <nav aria-label={t("Main")} className="space-y-5 p-4 lg:px-3 lg:pt-1">
            {parts.map(entries)}
          </nav>
          <div className="px-4 pb-4 lg:px-3">{entries({ title: t("You"), items: own })}</div>
          <div className="p-4 pt-0 lg:hidden">
            <Account me={me} onLeave={leave} />
          </div>
        </div>
      </header>

      <div className="min-w-0">
        <div className="sticky top-0 z-10 flex h-16 items-center gap-4 border-b border-border bg-card px-8 max-lg:hidden print:hidden">
          <div className="w-full max-w-md">
            <FindScreen me={me} />
          </div>
          <HelpButton />
          {kind === "society" && (
            <Link
              href="/messages"
              className="relative ml-auto grid size-11 shrink-0 place-items-center rounded-full hover:bg-accent"
            >
              <Bell aria-hidden className="size-5" />
              <span className="sr-only">{t("What is new")}</span>
              {unread > 0 && (
                <span
                  aria-hidden
                  className="absolute top-2.5 right-2.5 size-2.5 rounded-full bg-destructive ring-2 ring-card"
                />
              )}
            </Link>
          )}
          <div
            className={`max-w-72 border-l border-border pl-4 ${kind === "society" ? "" : "ml-auto"}`}
          >
            <Account me={me} onLeave={leave} />
          </div>
        </div>
        <main
          id="content"
          tabIndex={-1}
          inert={menuOpen}
          className="min-w-0 px-4 pt-6 pb-28 outline-none sm:px-8 lg:py-8 print:p-0"
        >
          <div className="mx-auto max-w-6xl space-y-6">
            {kind === "society" && <Alarms />}
            <AppMessages offer={path === "/" || path === "/gate"} />
            <AccountState me={me} />
            {me.mfa.needed && !me.mfa.enrolled && path !== "/security" && (
              <Notice tone="warning">
                <p>
                  {tx(
                    "<1>Your role needs two-step verification.</1> What it allows appears here once you have set it up.",
                    {},
                    { 1: (inner) => <strong className="font-semibold">{inner}</strong> },
                  )}
                </p>
                <Link href="/security" className="link">
                  {t("Set it up")}
                </Link>
              </Notice>
            )}
            <div>{elsewhere ? <Elsewhere societyId={elsewhere} /> : children}</div>
            <ReportProblem me={me} />
          </div>
        </main>
      </div>

      <nav
        aria-label={t("Shortcuts")}
        className="fixed inset-x-0 bottom-0 z-20 border-t border-border bg-card pb-[env(safe-area-inset-bottom)] lg:hidden print:hidden"
      >
        <ul className="mx-auto flex h-16 max-w-lg items-stretch">
          {shortcuts(items).map((item) => {
            const { Icon } = look(item);
            return (
              <li key={item.href} className="min-w-0 flex-1">
                <Link
                  href={item.href}
                  onClick={close}
                  aria-current={menuOpen ? undefined : current(item)}
                  className={tab}
                >
                  <Icon aria-hidden className="size-5.5" />
                  <span className="max-w-full truncate">{item.label}</span>
                  <Count
                    of={item.href === "/messages" ? unread : 0}
                    className="absolute top-1 left-1/2 ml-1"
                  />
                </Link>
              </li>
            );
          })}
          <li className="min-w-0 flex-1">
            <button
              type="button"
              aria-expanded={menuOpen}
              aria-controls="menu"
              onClick={() => setMenuAt(menuOpen ? undefined : path)}
              className={tab}
            >
              {menuOpen ? (
                <X aria-hidden className="size-5.5" />
              ) : (
                <LayoutGrid aria-hidden className="size-5.5" />
              )}
              {t("Menu")}
            </button>
          </li>
        </ul>
      </nav>

      {switching && (
        <Dialog title={t("Change workspace")} onClose={() => setSwitching(false)}>
          <WorkspaceList
            current={contextKey(me.context)}
            onDone={() => {
              setSwitching(false);
              router.push("/");
            }}
          />
          <div className="mt-6 flex justify-end">
            <Button onClick={() => setSwitching(false)}>{t("Stay here")}</Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}

const tab =
  "relative flex size-full flex-col items-center justify-center gap-0.5 px-0.5 text-[0.8125rem] font-medium text-muted-foreground aria-[current]:text-primary aria-expanded:text-primary";

function Count({ of, className }: { of: number; className: string }) {
  if (of === 0) return null;
  return (
    <span
      className={`rounded-full bg-warning px-1.5 text-xs leading-5 font-semibold text-foreground ${className}`}
    >
      {" "}
      {of} <span className="sr-only">{t("new")}</span>
    </span>
  );
}

function Account({ me, onLeave }: { me: Me; onLeave: () => void }) {
  const { display_name, email } = me.user;
  return (
    <div className="flex items-center gap-3">
      <span
        aria-hidden
        className="grid size-10 shrink-0 place-items-center rounded-full bg-primary-soft font-semibold text-primary"
      >
        {initials(display_name)}
      </span>
      <div className="min-w-0 flex-1 leading-tight">
        <p className="truncate font-medium">{display_name}</p>
        <p className="truncate text-sm text-muted-foreground">{email}</p>
      </div>
      <button
        type="button"
        onClick={onLeave}
        className="grid size-11 shrink-0 place-items-center rounded-lg hover:bg-accent"
      >
        <LogOut aria-hidden className="size-5" />
        <span className="sr-only">{t("Sign out")}</span>
      </button>
    </div>
  );
}

/** What holds for the whole account, and so stands above every screen. */
function AccountState({ me }: { me: Me }) {
  const path = usePathname();
  const { kind, read_only, support_until } = me.context;
  const pays = kind === "tenant" && me.permissions.includes("tenant.subscription.view");
  const subscription = useSubscription(pays);
  if (support_until) {
    return (
      <Notice tone="warning">
        {tx(
          "<1>You are here as support</1> until {support_until}. You can look, but change nothing. What you open is recorded and shown to the customer.",
          { support_until: formatDateTime(support_until) },
          { 1: (inner) => <strong className="font-semibold">{inner}</strong> },
        )}
      </Notice>
    );
  }
  const plan = pays && path !== "/plan" && (
    <Link href="/plan" className="link">
      {t("See plan and invoices")}
    </Link>
  );
  if (read_only) {
    return (
      <Notice tone="warning">
        <p>
          {tx(
            "<1>This account is suspended.</1> You can read everything, but nothing can be changed until it is active again. The gate keeps working.",
            {},
            { 1: (inner) => <strong className="font-semibold">{inner}</strong> },
          )}
        </p>
        {plan}
      </Notice>
    );
  }
  // The screen of the plan says it itself.
  if (subscription.data?.status !== "grace" || path === "/plan") return null;
  return (
    <Notice tone="warning">
      <p>{standing(subscription.data)}</p>
      {plan}
    </Notice>
  );
}

/** Shown instead of a record that belongs to a society the person is not working in at the moment. */
function Elsewhere({ societyId }: { societyId: string }) {
  const contexts = useContexts();
  const change = useSwitchContext(() => {}); // The address stays, and now fits the society.
  return (
    <Loaded query={contexts}>
      {(list) => {
        const target = list.find((c) => c.kind === "society" && c.society_id === societyId);
        if (!target) {
          return (
            <PageHeader
              title={t("You cannot open this")}
              intro={t("It belongs to a society in which you no longer have access.")}
            />
          );
        }
        return (
          <>
            <PageHeader
              title={t("This is in {society_name}", { society_name: target.society_name })}
              intro={t("You are working in another society at the moment.")}
            />
            <FormError message={change.error ? errorMessage(change.error) : undefined} />
            <Button variant="primary" busy={change.isPending} onClick={() => change.mutate(target)}>
              {t("Change to {society_name}", { society_name: target.society_name })}
            </Button>
          </>
        );
      }}
    </Loaded>
  );
}
