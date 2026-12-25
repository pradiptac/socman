import { describe, expect, it } from "vitest";

import type { ContextKind, Me } from "@/lib/api/client";

import { navigation, requiredStep } from "./navigation";

function person(kind: ContextKind, permissions: string[] = [], mfa: Partial<Me["mfa"]> = {}): Me {
  return {
    user: { id: "u", display_name: "Person", email: "person@example.com" },
    context: {
      kind,
      tenant_id: "t",
      tenant_name: "T",
      society_id: "s",
      society_name: "S",
      read_only: false,
    },
    roles: [],
    permissions,
    mfa: { enrolled: false, verified: false, needed: false, ...mfa },
  };
}

describe("navigation", () => {
  const labels = (me: Me) => navigation(me).map((item) => item.label);

  it("shows nothing without permissions", () => {
    expect(labels(person("society"))).toEqual([]);
  });

  it("shows platform staff only platform screens", () => {
    const me = person("platform", ["platform.tenant.view", "platform.audit.view"]);
    expect(labels(me)).toEqual(["Customer accounts", "Audit trail"]);
  });

  it("does not offer the list of societies inside one society", () => {
    const permissions = ["tenant.society.view", "society.settings.view", "iam.role.view"];
    expect(labels(person("society", permissions))).toEqual(["Society details", "Roles"]);
    expect(labels(person("tenant", permissions))).toEqual(["Societies", "Roles"]);
  });
});

describe("requiredStep", () => {
  it.each([
    ["nobody signed in", null, "/login"],
    ["a code is due", person("society", [], { enrolled: true }), "/verify"],
    ["no workspace yet", person("none"), "/workspaces"],
    ["complete", person("society", [], { enrolled: true, verified: true }), null],
    ["set-up still to do is shown inside", person("society", [], { needed: true }), null],
  ])("%s", (_, me, step) => {
    expect(requiredStep(me)).toBe(step);
  });
});
