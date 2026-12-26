"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { Plate } from "@/components/plate";
import { Button, Dialog, FormError, Loaded, Notice, PageHeader } from "@/components/ui";
import { WorkspaceList } from "@/features/auth/workspace-list";
import { clearDevice } from "@/features/gate/offline/sync";
import { forgetDrafts } from "@/features/maintenance/use-draft";
import { useUnread } from "@/features/messages/messages";
import { useSubscription } from "@/features/subscription/plan";
import { standing } from "@/features/subscription/words";
import { errorMessage, type Me } from "@/lib/api/client";
import { contextKey, contextLabel, useContexts, useSwitchContext } from "@/lib/contexts";
import { navigation, requiredStep } from "@/lib/navigation";
import { formatDateTime } from "@/lib/format";
import { useMe, useSignOut } from "@/lib/session";

/** Lets in only people with a complete session, and shows where they are on every screen. */
export function Shell({ children }: { children: ReactNode }) {
  const router = useRouter();
  const path = usePathname();
  const query = useMe();
  const step = query.data === undefined ? undefined : requiredStep(query.data);

  useEffect(() => {
    if (!step) return;
    const here = path + window.location.search;
    router.replace(here === "/" ? step : `${step}?next=${encodeURIComponent(here)}`);
  }, [step, path, router]);

  return (
    <Loaded query={query}>
      {(me) => (me && !step ? <Frame me={me}>{children}</Frame> : null)}
    </Loaded>
  );
}

function Frame({ me, children }: { me: Me; children: ReactNode }) {
  const router = useRouter();
  const path = usePathname();
  const signOut = useSignOut();
  const leave = async () => {
    forgetDrafts();
    // Entries that cannot be sent now stay, encrypted, for the next guard.
    await clearDevice().catch(() => {});
    await signOut();
  };
  const [switching, setSwitching] = useState(false);
  const [menuAt, setMenuAt] = useState<string>(); // The menu closes by itself when the path changes.
  const menuOpen = menuAt === path;
  const { kind } = me.context;

  const unread = useUnread();
  // Links in emails name the society they are about. The person may be working in another one.
  const wanted = useSearchParams().get("society");
  const elsewhere = wanted && wanted !== me.context.society_id ? wanted : undefined;

  // The home screen is above everything, so it does not hold the others.
  const holds = (href: string) => href !== "/" && (path === href || path.startsWith(`${href}/`));
  const link = (href: string, label: string, { count = 0, also = [] as string[] } = {}) => (
    <li key={href}>
      <Link
        href={href}
        onClick={() => setMenuAt(undefined)} // Also when it leads to the same screen.
        aria-current={path === href ? "page" : [href, ...also].some(holds) ? "true" : undefined}
        className="block rounded-md px-3 py-2 font-medium hover:bg-wall aria-[current]:bg-accent aria-[current]:text-white"
      >
        {label}
        {count > 0 && (
          <span className="ml-2 rounded bg-marigold-soft px-2 py-0.5 text-sm text-ink">
            {count} <span className="sr-only">new</span>
          </span>
        )}
      </Link>
    </li>
  );

  return (
    <div data-kind={kind} className="min-h-dvh lg:grid lg:grid-cols-[17rem_1fr] print:block">
      <a
        href="#content"
        className="sr-only rounded-md bg-white px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-10"
      >
        Skip to content
      </a>

      <header className="print:hidden border-line bg-white p-4 max-lg:border-b lg:sticky lg:top-0 lg:flex lg:h-dvh lg:flex-col lg:overflow-y-auto lg:border-r">
        <div className="flex items-start gap-3">
          <button
            type="button"
            onClick={() => setSwitching(true)}
            className="min-w-0 flex-1 rounded-lg text-xl hover:brightness-125"
          >
            <Plate {...contextLabel(me.context)} />
            <span className="mt-1 block px-3 text-left text-sm font-medium text-accent underline decoration-1 underline-offset-4">
              Change workspace
            </span>
          </button>
          <Button
            aria-expanded={menuOpen}
            aria-controls="menu"
            onClick={() => setMenuAt(menuOpen ? undefined : path)}
            className="lg:hidden"
          >
            Menu
          </Button>
        </div>

        <div
          id="menu"
          className={`${menuOpen ? "" : "max-lg:hidden"} mt-4 gap-6 lg:flex lg:flex-1 lg:flex-col lg:justify-between`}
        >
          <nav aria-label="Main">
            <ul className="space-y-1">
              {navigation(me).map((i) =>
                link(i.href, i.label, { also: i.also, count: i.href === "/messages" ? unread : 0 }),
              )}
            </ul>
          </nav>
          <div className="mt-4 border-t border-line pt-4">
            <p className="px-3 font-medium break-words">{me.user.display_name}</p>
            <p className="px-3 text-sm break-words text-muted">{me.user.email}</p>
            <ul className="mt-2">
              {me.permissions.includes("resident.self.view") && link("/my-details", "Your details")}
              {kind === "society" && link("/emails", "How messages reach you")}
              {link("/security", "Your sign-in")}
              <li>
                <button
                  type="button"
                  onClick={leave}
                  className="w-full rounded-md px-3 py-2 text-left font-medium hover:bg-wall"
                >
                  Sign out
                </button>
              </li>
            </ul>
          </div>
        </div>
      </header>

      <main
        id="content"
        tabIndex={-1}
        className="min-w-0 px-4 py-8 outline-none print:p-0 sm:px-8 lg:px-12"
      >
        <div className="max-w-5xl space-y-6">
          <AccountState me={me} />
          {me.mfa.needed && !me.mfa.enrolled && path !== "/security" && (
            <Notice tone="warning">
              <p>
                <strong className="font-semibold">Your role needs two-step verification.</strong>{" "}
                What it allows appears here once you have set it up.
              </p>
              <Link href="/security" className="link">
                Set it up
              </Link>
            </Notice>
          )}
          <div>{elsewhere ? <Elsewhere societyId={elsewhere} /> : children}</div>
        </div>
      </main>

      {switching && (
        <Dialog title="Change workspace" onClose={() => setSwitching(false)}>
          <WorkspaceList
            current={contextKey(me.context)}
            onDone={() => {
              setSwitching(false);
              router.push("/");
            }}
          />
          <div className="mt-6 flex justify-end">
            <Button onClick={() => setSwitching(false)}>Stay here</Button>
          </div>
        </Dialog>
      )}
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
        <strong className="font-semibold">You are here as support</strong> until{" "}
        {formatDateTime(support_until)}. You can look, but change nothing. What you open is recorded
        and shown to the customer.
      </Notice>
    );
  }
  const plan = pays && path !== "/plan" && (
    <Link href="/plan" className="link">
      See plan and invoices
    </Link>
  );
  if (read_only) {
    return (
      <Notice tone="warning">
        <p>
          <strong className="font-semibold">This account is suspended.</strong> You can read
          everything, but nothing can be changed until it is active again. The gate keeps working.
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
              title="You cannot open this"
              intro="It belongs to a society in which you no longer have access."
            />
          );
        }
        return (
          <>
            <PageHeader
              title={`This is in ${target.society_name}`}
              intro="You are working in another society at the moment."
            />
            <FormError message={change.error ? errorMessage(change.error) : undefined} />
            <Button variant="primary" busy={change.isPending} onClick={() => change.mutate(target)}>
              Change to {target.society_name}
            </Button>
          </>
        );
      }}
    </Loaded>
  );
}
