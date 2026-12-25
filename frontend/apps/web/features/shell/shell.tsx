"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { Plate } from "@/components/plate";
import { Button, Dialog, Loaded, Notice } from "@/components/ui";
import { WorkspaceList } from "@/features/auth/workspace-list";
import type { Me } from "@/lib/api/client";
import { contextKey, contextLabel } from "@/lib/contexts";
import { navigation, requiredStep } from "@/lib/navigation";
import { useMe, useSignOut } from "@/lib/session";

/** Lets in only people with a complete session, and shows where they are on every screen. */
export function Shell({ children }: { children: ReactNode }) {
  const router = useRouter();
  const path = usePathname();
  const query = useMe();
  const step = query.data === undefined ? undefined : requiredStep(query.data);

  useEffect(() => {
    if (step) router.replace(path === "/" ? step : `${step}?next=${encodeURIComponent(path)}`);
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
  const [switching, setSwitching] = useState(false);
  const [menuAt, setMenuAt] = useState<string>(); // The menu closes by itself when the path changes.
  const menuOpen = menuAt === path;
  const { kind } = me.context;

  const link = (href: string, label: string) => (
    <li key={href}>
      <Link
        href={href}
        aria-current={
          path === href ? "page" : href !== "/" && path.startsWith(`${href}/`) ? "true" : undefined
        }
        className="block rounded-md px-3 py-2 font-medium hover:bg-wall aria-[current]:bg-accent aria-[current]:text-white"
      >
        {label}
      </Link>
    </li>
  );

  return (
    <div data-kind={kind} className="min-h-dvh lg:grid lg:grid-cols-[17rem_1fr]">
      <a
        href="#content"
        className="sr-only rounded-md bg-white px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-10"
      >
        Skip to content
      </a>

      <header className="border-line bg-white p-4 max-lg:border-b lg:sticky lg:top-0 lg:flex lg:h-dvh lg:flex-col lg:overflow-y-auto lg:border-r">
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
            <ul className="space-y-1">{navigation(me).map((i) => link(i.href, i.label))}</ul>
          </nav>
          <div className="mt-4 border-t border-line pt-4">
            <p className="px-3 font-medium break-words">{me.user.display_name}</p>
            <p className="px-3 text-sm break-words text-muted">{me.user.email}</p>
            <ul className="mt-2">
              {link("/security", "Your sign-in")}
              <li>
                <button
                  type="button"
                  onClick={() => signOut()}
                  className="w-full rounded-md px-3 py-2 text-left font-medium hover:bg-wall"
                >
                  Sign out
                </button>
              </li>
            </ul>
          </div>
        </div>
      </header>

      <main id="content" tabIndex={-1} className="min-w-0 px-4 py-8 outline-none sm:px-8 lg:px-12">
        <div className="max-w-5xl space-y-6">
          {me.context.read_only && (
            <Notice tone="warning">
              <strong className="font-semibold">This account is suspended.</strong> You can read
              everything, but nothing can be changed until it is active again.
            </Notice>
          )}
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
          <div>{children}</div>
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
