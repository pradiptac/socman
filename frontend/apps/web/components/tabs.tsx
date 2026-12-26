"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import type { NavItem } from "@/lib/navigation";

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
    <nav aria-label={label} className="mb-6 border-b border-line print:hidden">
      <ul className="flex flex-wrap gap-x-6">
        {screens.map((screen) => (
          <li key={screen.href}>
            <Link
              href={screen.href}
              aria-current={
                path === screen.href ? "page" : closeness(screen) === closest || undefined
              }
              className="-mb-px block border-b-3 border-transparent py-2 font-medium text-muted hover:text-ink aria-[current]:border-accent aria-[current]:text-accent"
            >
              {screen.label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
