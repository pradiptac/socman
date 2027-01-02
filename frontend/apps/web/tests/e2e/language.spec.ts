import { leftovers, readInHindi } from "./hindi";
import { expect, inspect, signIn, test } from "./kit";

const walks: Record<string, string[]> = {
  "resident@example.com": [
    "/",
    "/messages",
    "/safety",
    "/visitors",
    "/helpers",
    "/parcels",
    "/material",
    "/my-bills",
    "/maintenance",
    "/places",
    "/place-bookings",
    "/clubs",
    "/notices",
    "/documents",
    "/calendar",
    "/letters",
    "/works",
    "/committees",
    "/meetings",
    "/resolutions",
    "/my-details",
    "/emails",
    "/security",
    "/requests",
    "/vehicles",
    "/neighbours",
    "/incidents",
    "/adverts",
    "/services",
    "/homes-on-offer",
    "/my-adverts",
    "/pets",
    "/find-help",
    "/language",
  ],
  "guard.back@example.com": [
    "/",
    "/gate",
    "/parcels",
    "/material",
    "/incidents",
    "/patrol",
    "/safety",
  ],
  "technician@example.com": ["/", "/work", "/maintenance", "/my-work", "/notices"],
  "gardener@example.com": ["/", "/my-work"],
};

for (const [email, paths] of Object.entries(walks)) {
  test(`${email} reads their screens in Hindi`, async ({ page }) => {
    test.setTimeout(120_000);
    await signIn(page, email);
    if (email === "resident@example.com")
      await page.getByRole("button", { name: /Lakeview Residency/ }).click();
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    await readInHindi(page, paths);
    const who = email.split("@")[0];
    // "/" sends these two on to their own screen, which must not happen while it is looked at.
    const home = { "guard.back": "/gate", gardener: "/my-work" }[who!] ?? "/";
    await page.goto(home);
    await inspect(page, `hindi-${who}`);
    await page.setViewportSize({ width: 360, height: 740 });
    await inspect(page, `phone-hindi-${who}`);
  });
}

test("a language chosen before signing in becomes the person's own", async ({ page, context }) => {
  await page.goto("/login");
  await page.getByRole("button", { name: "हिन्दी" }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await expect(page.locator("input[type=email]")).toBeVisible();
  expect(await leftovers(page)).toEqual([]);
  await inspect(page, "hindi-sign-in");

  // The server answers in Hindi too.
  await page.locator("input[type=email]").fill("palm.desk@example.com");
  await page.locator("input[type=password]").fill("not this one at all");
  await page.locator("button[type=submit]").click();
  await expect(page.getByRole("alert").filter({ hasText: /पासवर्ड/ })).toBeVisible();
  expect(await leftovers(page)).toEqual([]);
  await page.locator("input[type=password]").fill("communityos-dev");
  await page.locator("button[type=submit]").click();
  await expect(page.getByRole("link", { name: "भाषा" })).toBeVisible();

  // Another device follows the account.
  await context.clearCookies();
  await page.goto("/login");
  await signIn(page, "palm.desk@example.com");
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await page.goto("/language");
  await expect(page.getByRole("radio", { name: "हिन्दी" })).toBeChecked();
  await inspect(page, "hindi-language");
  await page.getByRole("radio", { name: "English" }).click();
  await expect(page.getByRole("heading", { name: "Language" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await inspect(page, "language");
});

for (const [code, name] of [
  ["kn", "ಕನ್ನಡ"],
  ["mr", "मराठी"],
] as const) {
  test(`the sign-in and the gate without a connection speak ${name}`, async ({ page }) => {
    await page.goto("/login");
    await page.getByRole("button", { name }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", code);
    await expect(page.locator("input[type=email]")).toBeVisible();
    expect(await leftovers(page)).toEqual([]);
    await inspect(page, `sign-in-${code}`);
    await page.goto("/gate/offline");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    expect(await leftovers(page)).toEqual([]);
  });
}
