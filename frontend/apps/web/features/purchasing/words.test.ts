import { describe, expect, it } from "vitest";

import { approvalsFor, billState, contractState, lineTotal, quantity, requestState } from "./words";

describe("what a purchase waits for", () => {
  const request = { status: "accepted", order_status: null, quotations: null } as const;
  it("says the next step of a request, and then that of its order", () => {
    expect(requestState({ ...request, status: "requested" })[0]).toBe("Waits for purchasing");
    expect(requestState(request)[0]).toBe("Accepted, not ordered yet");
    expect(requestState({ ...request, quotations: "open" })).toEqual([
      "Vendors are asked for prices",
      false,
    ]);
    expect(requestState({ ...request, quotations: "closed" })[1]).toBe(true);
    expect(requestState({ ...request, quotations: "closed", order_status: "received" })[0]).toBe(
      "Delivered",
    );
  });

  it("tells a late bill from one that is paid", () => {
    const bill = {
      status: "approved",
      due_on: "2026-12-01",
      paid_minor: 0,
      total_minor: 500,
    } as const;
    expect(billState(bill, "2026-12-01")[0]).toBe("To pay");
    expect(billState(bill, "2026-12-02")).toEqual(["Late", true]);
    expect(billState({ ...bill, paid_minor: 200 }, "2026-12-01")[0]).toBe("Partly paid");
    expect(billState({ ...bill, paid_minor: 500 }, "2027-01-01")).toEqual(["Paid", false]);
  });

  it("knows when a contract runs", () => {
    const contract = {
      status: "approved",
      starts_on: "2026-01-01",
      ends_on: "2026-12-31",
    } as const;
    expect(contractState(contract, "2026-12-31")[0]).toBe("Runs");
    expect(contractState(contract, "2027-01-01")[0]).toBe("Over");
    expect(contractState(contract, "2025-12-31")[0]).toMatch(/^Starts on/);
  });
});

describe("amounts", () => {
  it("multiplies without the errors of fractions", () => {
    expect(lineTotal(3, 1999)).toBe(5997);
    expect(lineTotal(1.005, 1000)).toBe(1005);
    expect(lineTotal(0.333, 100)).toBe(33);
    expect(quantity(2.5, "metres")).toBe("2.5 metres");
    expect(quantity(1, "pieces")).toBe("1 piece");
    expect(quantity(1, "job")).toBe("1 job");
  });

  it("asks for as many approvals as the limits say", () => {
    const rules = { one_approval_minor: 1_000_000, two_approvals_minor: 10_000_000 };
    expect(approvalsFor(1_000_000, rules)).toBe("one");
    expect(approvalsFor(1_000_001, rules)).toBe("two");
    expect(approvalsFor(10_000_001, rules)).toBe("resolution");
  });
});
