import { expect, it } from "vitest";

import { shown } from "./words";

it("shows each cell by its kind", () => {
  expect(shown(125050, "money", "INR")).toBe("1,250.50");
  expect(shown(-100, "money", "INR")).toBe("−1.00");
  expect(shown(485, "minutes", "INR")).toBe("8:05");
  expect(shown(45, "tenths", "INR")).toBe("4.5");
  expect(shown(0, "count", "INR")).toBe("0");
  expect(shown(null, "money", "INR")).toBe("");
  expect(shown("2026-04-01", "month", "INR")).toMatch(/2026/);
  expect(shown("Total", "month", "INR")).toBe("Total");
  expect(shown("2026-04-01", "text", "INR")).toBe("2026-04-01");
});
