import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

const picture = {
  name: "screen.png",
  mimeType: "image/png",
  buffer: Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
    "base64",
  ),
};

test("somebody reports a problem, and the answer comes back", async ({ page, browser }) => {
  test.setTimeout(150_000);
  const about = `The button to invite does nothing ${Date.now()}`;
  const dialog = page.getByRole("dialog");
  await signIn(page, "palm.host@example.com");
  await page.getByRole("link", { name: "Visitors", exact: true }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Visitors" })).toBeVisible();

  // What the screen is for.
  await page.getByRole("button", { name: "How does this work?" }).click();
  await expect(dialog.getByText(/^Invite a visitor: say who comes/)).toBeVisible();
  await inspect(page, "help");
  await dialog.getByRole("button", { name: "Close" }).first().click();

  await page.getByRole("button", { name: "Report a problem" }).click();
  await dialog.getByRole("button", { name: "Send the report" }).click();
  await expect(dialog.getByText("This is required.").or(dialog.getByRole("alert"))).toBeVisible();
  await dialog.getByLabel("What happened?").fill(about);
  await dialog
    .getByLabel("Picture (optional)")
    .setInputFiles({ ...picture, name: "a.txt", mimeType: "text/plain" });
  await expect(dialog.getByText("Choose a JPEG or PNG file.")).toBeVisible();
  await inspect(page, "report-a-problem");
  await dialog.getByLabel("Picture (optional)").setInputFiles(picture);
  await dialog.getByRole("button", { name: "Send the report" }).click();
  await expect(page.getByText(/^Your report is with the office\./)).toBeVisible();

  const office = await (await browser.newContext()).newPage();
  const ask = office.getByRole("dialog");
  const mine = office.getByRole("listitem").filter({ hasText: about });
  await signIn(office, "palm.secretary@example.com");
  await expect(office.getByRole("link", { name: /about the application waits?/ })).toBeVisible();
  await office.goto("/problems");
  await expect(mine.getByText("Harini", { exact: false }).first()).toBeVisible();
  await expect(mine.getByRole("link", { name: /^Open the screen/ })).toHaveAttribute(
    "href",
    "/visitors",
  );
  await inspect(office, "problems");
  await mine.getByRole("button", { name: /^Pass on/ }).click();
  await ask.getByLabel("What you want to add (optional)").fill("It is so on two phones.");
  await ask.getByLabel("Show them the picture too").check();
  await inspect(office, "problem-pass-on");
  await ask.getByRole("button", { name: "Pass it on" }).click();
  await expect(office.getByText(/^The report was passed on\./)).toBeVisible();
  await expect(mine.getByText("Passed on", { exact: true })).toBeVisible();

  // Our own staff learn what happened, and not to whom.
  const staff = await (await browser.newContext()).newPage();
  const answer = staff.getByRole("dialog");
  await signIn(staff, "reports@example.com");
  await turnOnTwoStep(staff);
  await staff.getByRole("link", { name: "Reports from societies" }).click();
  const passed = staff.getByRole("listitem").filter({ hasText: about });
  await expect(passed.getByText("It is so on two phones.")).toBeVisible();
  await expect(staff.getByText("Harini")).toHaveCount(0);
  await expect(passed.getByRole("button", { name: /^Open the picture/ })).toBeVisible();
  await inspect(staff, "passed-problems");
  await passed.getByRole("button", { name: /^Answer/ }).click();
  await answer.getByLabel("Answer").fill("It works again since this morning.");
  await answer.getByRole("button", { name: "Send the answer" }).click();
  await expect(staff.getByText("The answer was sent.")).toBeVisible();

  await office.reload();
  await expect(mine.getByText("It works again since this morning.")).toBeVisible();
  await mine.getByRole("button", { name: /^Answer/ }).click();
  await ask.getByLabel("Answer").fill("Please try it again. It is repaired.");
  await ask.getByRole("button", { name: "Send the answer" }).click();
  await expect(office.getByText(/^The answer was sent, and the report is closed/)).toBeVisible();

  await page.getByRole("link", { name: "Your reports" }).first().click();
  await expect(page.getByText("Please try it again. It is repaired.")).toBeVisible();
  await inspect(page, "my-reports");
  await page.setViewportSize({ width: 360, height: 740 });
  await inspect(page, "phone-my-reports");
  await page.getByRole("button", { name: "How does this work?" }).isVisible();
  await readInHindi(page, ["/my-reports"]);
  await readInHindi(staff, ["/passed-problems"]);
  await readInHindi(office, ["/problems"]);
});

test("somebody downloads what is stored about them", async ({ page }) => {
  await signIn(page, "palm.host@example.com");
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await page.goto("/security");
  await page.getByRole("button", { name: "Download a copy of your data" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Your password").fill("not this one");
  await dialog.getByRole("button", { name: "Download" }).click();
  await expect(dialog.getByRole("alert").or(dialog.getByText(/password/i).last())).toBeVisible();
  await inspect(page, "my-data");
  await dialog.getByLabel("Your password").fill("communityos-dev");
  const file = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "Download" }).click();
  expect((await file).suggestedFilename()).toBe("my-data.html");
  await expect(page.getByText(/^The file is on its way/)).toBeVisible();
});
