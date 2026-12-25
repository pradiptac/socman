import type { Me } from "@/lib/api/client";

export type NavItem = { href: string; label: string };

/** Screens the person can open in the active workspace. The API checks every call again. */
export function navigation(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const { kind, society_id } = me.context;
  const items: (NavItem | false)[] = [
    kind === "platform" &&
      can("platform.tenant.view") && { href: "/accounts", label: "Customer accounts" },
    kind === "tenant" && can("tenant.society.view") && { href: "/societies", label: "Societies" },
    kind === "society" &&
      can("society.settings.view") && {
        href: `/societies/${society_id}`,
        label: "Society details",
      },
    can("iam.membership.view") && { href: "/people", label: "People" },
    can("iam.role.view") && { href: "/roles", label: "Roles" },
    can(kind === "platform" ? "platform.audit.view" : "audit.event.view") && {
      href: "/audit",
      label: "Audit trail",
    },
  ];
  return items.filter((item) => item !== false);
}

/** Where a signed-in person must go before anything else, or null when they can carry on. */
export function requiredStep(me: Me | null): "/login" | "/verify" | "/workspaces" | null {
  if (!me) return "/login";
  if (me.mfa.enrolled && !me.mfa.verified) return "/verify";
  if (me.context.kind === "none") return "/workspaces";
  return null;
}
