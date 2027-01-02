"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import type { NavItem } from "@/lib/navigation";

/** On a phone the row can be wider than the screen, and the open tab has to be in sight. */
function bringIntoSight(link: HTMLAnchorElement | null) {
  const row = link?.closest("nav");
  if (!link || !row) return;
  row.scrollLeft = link.offsetLeft - (row.clientWidth - link.offsetWidth) / 2;
}

/** The screens of one part of the work beside each other. With only one there is nothing to show. */
export function Tabs({ label, screens }: { label: string; screens: NavItem[] }) {
  const path = usePathname();
  if (screens.length < 2) return null;
  // One screen may lie below another in the address. The closest one is where the reader is.
  const closeness = ({ href, also = [] }: NavItem) =>
    Math.max(
      0,
      ...[href, ...also]
        .filter((place) => path === place || path.startsWith(`${place}/`))
        .map((place) => place.length),
    );
  const closest = Math.max(1, ...screens.map(closeness));
  return (
    <nav
      aria-label={label}
      className="relative mb-6 print:hidden max-sm:-mx-4 max-sm:overflow-x-auto max-sm:px-4"
    >
      <ul className="flex w-fit rounded-xl bg-muted p-1 sm:max-w-full sm:flex-wrap">
        {screens.map((screen) => {
          const current =
            path === screen.href ? "page" : closeness(screen) === closest || undefined;
          return (
            <li key={screen.href}>
              <Link
                href={screen.href}
                ref={current ? bringIntoSight : undefined}
                aria-current={current}
                className="flex min-h-9 items-center rounded-lg px-2.5 text-[0.9375rem] font-medium whitespace-nowrap text-muted-foreground hover:text-foreground aria-[current]:bg-card aria-[current]:text-primary aria-[current]:shadow-xs"
              >
                {screen.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
