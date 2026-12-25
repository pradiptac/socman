"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { maintenanceScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

/** The screens of maintenance beside each other. Residents have only one, and see nothing here. */
export function MaintenanceTabs() {
  const { me } = useCurrent();
  const path = usePathname();
  const screens = maintenanceScreens(me);
  if (screens.length < 2) return null;
  return (
    <nav aria-label="Maintenance" className="mb-6 border-b border-line">
      <ul className="flex flex-wrap gap-x-6">
        {screens.map(({ href, label }) => (
          <li key={href}>
            <Link
              href={href}
              aria-current={path === href ? "page" : path.startsWith(`${href}/`) || undefined}
              className="-mb-px block border-b-3 border-transparent py-2 font-medium text-muted hover:text-ink aria-[current]:border-accent aria-[current]:text-accent"
            >
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
