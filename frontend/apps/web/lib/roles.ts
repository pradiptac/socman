"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call, type ContextKind } from "@/lib/api/client";

export function useRoles(enabled = true) {
  return useQuery({
    queryKey: ["roles"],
    queryFn: async () => (await call(api.GET("/iam/roles"))).data,
    enabled,
    staleTime: Infinity, // Roles change only with a new version of the application.
  });
}

type Role = { assignable_scopes: string[] };

/** A role for one gate instead of the whole society. */
export const belongsToGate = (role: Role) =>
  role.assignable_scopes.includes("gate") && !role.assignable_scopes.includes("society");

/** Whether the role can be given in a workspace of this kind. Gates are part of a society. */
export const isRoleOf = (role: Role, kind: ContextKind) =>
  role.assignable_scopes.includes(kind) || (kind === "society" && belongsToGate(role));
