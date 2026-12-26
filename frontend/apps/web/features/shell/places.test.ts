import { Circle } from "lucide-react";
import { expect, test } from "vitest";

import type { Me } from "@/lib/api/client";
import { navigation } from "@/lib/navigation";

import { allScreens } from "./finder";
import { look, shortcuts } from "./places";

/** Someone who may do everything, in one kind of place. */
function person(kind: string, roles = ["society_admin", "resident"]): Me {
  const permissions = { includes: () => true };
  return { context: { kind, society_id: "s" }, roles, permissions } as unknown as Me;
}

const kinds = ["society", "tenant", "platform"];

test.each(kinds)("every screen in the menu of a %s has its own picture", (kind) => {
  const plain = navigation(person(kind)).filter((item) => look(item).Icon === Circle);
  expect(plain.map((item) => item.href)).toEqual([]);
});

test("the bar on a phone holds at most four screens, in the order of the menu", () => {
  const labels = (me: Me) => shortcuts(navigation(me)).map((item) => item.label);
  expect(labels(person("society", ["resident"]))).toHaveLength(4);
  expect(labels(person("society", ["resident"]))[0]).toBe("Home");
  expect(labels(person("society", ["gate_guard"]))).toContain("Gate");
  expect(labels(person("tenant"))[0]).toBe("Societies");
});

test("every screen is found once, also those behind one entry of the menu", () => {
  const screens = allScreens(person("society"));
  const names = screens.map(({ part, item }) => `${part}/${item.label}`);
  expect(new Set(names).size).toBe(names.length);
  expect(names).toContain("Accounts/Monthly bills");
  expect(names).toContain("/Visitors");
  expect(allScreens(person("society", ["gate_guard"])).some(({ part }) => part)).toBe(false);
});
