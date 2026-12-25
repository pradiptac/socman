"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import type { NavItem } from "@/lib/navigation";

/** The screens of one part of the work beside each other. With only one there is nothing to show. */
export function Tabs({ label, screens }: { label: string; screens: NavItem[] }) {
  const path = usePathname();
  if (screens.length < 2) return null;
  const inside = ({ href, also = [] }: NavItem) =>
    [href, ...also].some((place) => path === place || path.startsWith(`${place}/`));
  return (
    <nav aria-label={label} className="mb-6 border-b border-line print:hidden">
      <ul className="flex flex-wrap gap-x-6">
        {screens.map((screen) => (
          <li key={screen.href}>
            <Link
              href={screen.href}
              aria-current={path === screen.href ? "page" : inside(screen) || undefined}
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
