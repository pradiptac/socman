import type { Browser, Page } from "@playwright/test";

import { expect, film, inspect, signIn, test, turnOnTwoStep } from "./kit";

// One after the other: they share the main gate, where only one shift of a guard can be open.
test.describe.configure({ mode: "serial" });
test.setTimeout(90_000);

const phoneSize = { viewport: { width: 360, height: 740 }, hasTouch: true };
const tabletSize = { viewport: { width: 820, height: 1180 }, hasTouch: true };

async function hostPhone(browser: Browser) {
  const context = await browser.newContext({
    ...phoneSize,
    permissions: ["clipboard-read", "clipboard-write"],
  });
  const page = await context.newPage();
  await signIn(page, "host@example.com");
  await expect(page.getByRole("heading", { name: "Hello, Hema Host" })).toBeVisible();
  return page;
}

/** The gate asks for news every five seconds. */
const news = { timeout: 12_000 };

async function go(page: Page, name: string) {
  await expect(page.locator("#content")).toBeVisible();
  const menu = page.getByRole("button", { name: "Menu" });
  if (await menu.isVisible()) await menu.click();
  // Messages show how many are new.
  const link = new RegExp(`^${name}( ?\\d+ new)?$`);
  await page.locator("#menu").getByRole("link", { name: link }).click();
  const title = name === "Home" ? /^Hello/ : name;
  await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
}

async function startShift(page: Page, email = "guard@example.com", gate = "Main gate") {
  await signIn(page, email);
  await page.getByRole("button", { name: gate }).click();
  await expect(page.getByRole("heading", { level: 1, name: gate })).toBeVisible();
}

async function endShift(page: Page, note = "") {
  await page.getByRole("button", { name: "End shift" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Note for the next guard (optional)").fill(note);
  await dialog.getByRole("button", { name: "End shift" }).click();
  await expect(page.getByRole("heading", { name: "Start your shift" })).toBeVisible();
}

async function enter(page: Page, code: string) {
  await page.getByRole("textbox", { name: /^(Code|QR code) of the visitor/ }).fill(code);
  await page.getByRole("button", { name: "Check code" }).click();
}

/** Invites someone and returns what the message to them holds. */
async function invite(page: Page, name: string, several = false, people: string[] = []) {
  await go(page, "Visitors");
  await page.getByRole("button", { name: "Invite a visitor" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Name of the visitor").fill(name);
  if (people.length) {
    await dialog.getByLabel("Names of a group (optional)").fill(people.join("\n"));
    await expect(dialog.getByLabel("How many people")).toHaveCount(0);
    await inspect(page, "phone-invite-group");
  } else await dialog.getByLabel("How many people").fill("2");
  if (several) {
    await dialog.getByLabel("How often").selectOption("Several visits");
    const day = await dialog.getByLabel("From", { exact: true }).inputValue();
    await dialog.getByLabel("Until", { exact: true }).fill(day);
    await inspect(page, "phone-invite");
  }
  await dialog.getByRole("button", { name: "Make a code" }).click();
  await expect(dialog.getByRole("heading", { name: `Code for ${name}` })).toBeVisible();
  await dialog.getByRole("button", { name: `Send to ${name}` }).click();
  await expect(dialog.getByText("The message was copied.")).toBeVisible();
  const message = await page.evaluate(() => navigator.clipboard.readText());
  const link = message.match(/http\S+/)![0];
  await inspect(page, "phone-code");
  await dialog.getByRole("button", { name: "Done" }).click();
  return { link, token: link.split("#")[1]!, digits: message.match(/\d{3} \d{3}$/)![0] };
}

/** How many shifts and entries the browser stores. */
const keptOn = (page: Page) =>
  page.evaluate(async () => {
    const db = await new Promise<IDBDatabase>((resolve) => {
      const request = indexedDB.open("communityos-gate");
      request.onsuccess = () => resolve(request.result);
    });
    const count = (name: string) =>
      new Promise<number>((resolve) => {
        const request = db.transaction(name).objectStore(name).count();
        request.onsuccess = () => resolve(request.result);
      });
    return [await count("shift"), await count("events")];
  });

test("an invited visitor comes in with the code and leaves", async ({ browser, playwright }) => {
  const host = await hostPhone(browser);
  const once = await invite(host, "Vikram Visitor");
  const daily = await invite(host, "Tara Tutor", true);
  await expect(host.getByText("Tara Tutor is invited.")).toBeVisible();
  await inspect(host, "phone-visitors");

  const visitor = await (await browser.newContext(phoneSize)).newPage();
  await visitor.goto(once.link);
  await expect(visitor.getByRole("img", { name: "QR code for the gate" })).toBeVisible();
  await inspect(visitor, "phone-pass");

  const guard = await (await browser.newContext(tabletSize)).newPage();
  await signIn(guard, "guard@example.com");
  await expect(guard.getByRole("button", { name: "Main gate" })).toBeVisible();
  // Only the gate of their role is offered.
  await expect(guard.getByRole("button", { name: "Back gate" })).toHaveCount(0);
  await inspect(guard, "tablet-start-shift");
  await guard.getByRole("button", { name: "Main gate" }).click();
  await enter(guard, "12");
  await expect(guard.getByText("Enter all six digits, or scan the QR code.")).toBeVisible();
  await enter(guard, once.digits);
  const dialog = guard.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: "Vikram Visitor" })).toBeVisible();
  await expect(dialog.getByText("B-201")).toBeVisible();
  await inspect(guard, "tablet-checked");
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("Vikram Visitor came in.")).toBeVisible();
  await expect(guard.getByRole("button", { name: "Record exit of Vikram Visitor" })).toBeVisible();
  await inspect(guard, "tablet-desk");

  await enter(guard, once.token);
  await dialog.getByRole("button", { name: "Record exit" }).click();
  await expect(guard.getByText("Vikram Visitor left.")).toBeVisible();
  await enter(guard, once.digits);
  await expect(guard.getByText(/has been used/)).toBeVisible();

  // The same with the camera. A browser gets its film when it starts.
  const withCamera = await playwright.chromium.launch({
    args: [
      "--use-fake-ui-for-media-stream",
      "--use-fake-device-for-media-stream",
      `--use-file-for-fake-video-capture=${await film(daily.token)}`,
    ],
  });
  const second = await (
    await withCamera.newContext({ ...tabletSize, baseURL: new URL(once.link).origin })
  ).newPage();
  await signIn(second, "guard@example.com");
  await second.getByRole("button", { name: "Scan QR code" }).click();
  await expect(
    second.getByRole("dialog").getByRole("heading", { name: "Tara Tutor" }),
  ).toBeVisible();
  await second.getByRole("dialog").getByRole("button", { name: "Let in" }).click();
  await expect(second.getByText("Tara Tutor came in.")).toBeVisible();
  await withCamera.close();

  // The household sees who came, and can cancel an invitation.
  await host.reload();
  const came = host.getByRole("region", { name: "Who came" });
  await came.getByRole("link", { name: "Vikram Visitor" }).click();
  await expect(host.getByText("Left", { exact: true }).first()).toBeVisible();
  await inspect(host, "phone-visit");
  await go(host, "Visitors");
  await host.getByRole("link", { name: "Tara Tutor" }).first().click();
  await expect(host.getByRole("heading", { level: 1, name: "Tara Tutor" })).toBeVisible();
  await inspect(host, "phone-invitation");
  await host.getByRole("button", { name: "Cancel invitation" }).click();
  await host.getByRole("dialog").getByRole("button", { name: "Cancel invitation" }).click();
  await expect(host.getByText("The invitation was cancelled.")).toBeVisible();
  await enter(guard, daily.digits);
  await dialog.getByRole("button", { name: "Record exit" }).click();
  await expect(guard.getByText("Tara Tutor left.")).toBeVisible();
  await enter(guard, daily.digits);
  await expect(guard.getByText(/cancelled/)).toBeVisible();
  await endShift(guard, "The lamp at the barrier is broken.");
});

test("the household answers for a visitor without a code", async ({ browser }) => {
  const host = await hostPhone(browser);
  await go(host, "Your details");
  const calls = host.getByRole("checkbox", {
    name: "The gate may phone me when someone is waiting",
  });
  if (!(await calls.isEnabled())) {
    await host.getByRole("button", { name: /phone number/ }).click();
    await host.getByRole("dialog").getByLabel("Phone").fill("+91 98000 44444");
    await host.getByRole("dialog").getByRole("button", { name: "Save number" }).click();
  }
  await calls.click();
  await expect(calls).toBeChecked();
  await inspect(host, "phone-gate-calls");

  const guard = await (await browser.newContext(tabletSize)).newPage();
  await startShift(guard);
  await expect(guard.getByText("The lamp at the barrier is broken.")).toBeVisible();
  const dialog = guard.getByRole("dialog");
  const register = async (name: string) => {
    await guard.getByRole("button", { name: "Visitor without a code" }).click();
    await dialog.getByLabel("Going to").fill("Hema");
    await dialog.getByRole("button", { name: /B-201/ }).click();
    await dialog.getByLabel("Name or company").fill(name);
  };
  await guard.getByRole("button", { name: "Visitor without a code" }).click();
  await dialog.getByRole("button", { name: "Ask the household" }).click();
  await expect(dialog.getByText("Choose a unit.")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await register("Speedy Parcels");
  await inspect(guard, "tablet-walk-in");
  await dialog.getByRole("button", { name: "Ask the household" }).click();
  await expect(guard.getByText(/^Asked at .* The household can answer until/)).toBeVisible();
  // The guard can phone, but never sees the number.
  await expect(
    guard.getByRole("button", { name: "Phone the household about Speedy Parcels" }),
  ).toBeVisible();
  const called = guard.waitForResponse(/\/calls$/);
  await guard.getByRole("button", { name: "Phone the household about Speedy Parcels" }).click();
  expect((await called).status()).toBe(200);
  await expect(guard.getByText(/98000/)).toHaveCount(0);
  // Nobody waits five minutes here, so the browser is told that they are over. The API knows better.
  await guard.route(/\/desk$/, async (route) => {
    const answer = await route.fetch();
    const body = await answer.json();
    for (const visit of body.data.visits) if (visit.answer_by) visit.answer_by = body.data.now;
    await route.fulfill({ response: answer, json: body });
  });
  await guard.getByRole("button", { name: "Let in with a reason Speedy Parcels" }).click();
  await dialog.getByLabel("Reason").fill("The host is expecting them");
  await inspect(guard, "tablet-decide");
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await guard.unroute(/\/desk$/);

  await go(host, "Home");
  await expect(host.getByRole("link", { name: "Speedy Parcels" })).toBeVisible();
  await inspect(host, "phone-waiting");
  await host.getByRole("button", { name: "Let in Speedy Parcels", exact: true }).click();
  await expect(host.getByText("The gate lets Speedy Parcels in.")).toBeVisible();
  await expect(guard.getByText("The household said yes.", { exact: true })).toBeVisible(news);
  await inspect(guard, "tablet-approved");
  await guard.getByRole("button", { name: "Let in Speedy Parcels" }).click();
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("Speedy Parcels came in.")).toBeVisible();

  await register("Salesperson");
  await dialog.getByRole("button", { name: "Ask the household" }).click();
  await host.reload();
  await host.getByRole("button", { name: "Do not let in Salesperson" }).click();
  await expect(guard.getByText("The household said no.", { exact: true })).toBeVisible(news);
  await expect(guard.getByRole("button", { name: "Let in Salesperson" })).toHaveCount(0);
  await guard.getByRole("button", { name: "Did not come in Salesperson" }).click();
  await dialog.getByRole("button", { name: "Take off the list" }).click();
  await expect(guard.getByText("Salesperson did not come in.")).toBeVisible();

  // Only in an emergency does nobody have to be asked. The supervisor sees it.
  await guard.getByRole("button", { name: "Emergency: let in now" }).click();
  await dialog.getByLabel("Who").fill("Ambulance");
  await dialog.getByLabel("Reason").fill("Someone fell on the stairs of block A");
  await inspect(guard, "tablet-emergency");
  await dialog.getByRole("button", { name: "Let in now" }).click();
  await expect(guard.getByText("Ambulance came in.")).toBeVisible();

  const supervisor = await (await browser.newContext()).newPage();
  await signIn(supervisor, "supervisor@example.com");
  await supervisor.getByRole("link", { name: /exceptions? at the gates/ }).click();
  await expect(supervisor.getByRole("heading", { level: 1, name: "Gate log" })).toBeVisible();
  await inspect(supervisor, "gate-log");
  await supervisor.getByRole("button", { name: "Review Ambulance" }).click();
  await supervisor.getByLabel("What you found").fill("Checked with block A. It was right.");
  await supervisor.getByRole("button", { name: "Record review" }).click();
  await expect(supervisor.getByText("The review was recorded.")).toBeVisible();
  await expect(supervisor.getByText("Ambulance")).toHaveCount(0);
  await supervisor.getByRole("button", { name: "Everything" }).click();
  await expect(supervisor.getByText("Checked with block A. It was right.")).toBeVisible();
  await endShift(guard);
});

test("a visitor asks a home with the code at the gate", async ({ browser }) => {
  const admin = await (await browser.newContext()).newPage();
  await signIn(admin, "gates.admin@example.com");
  await turnOnTwoStep(admin);
  await admin.getByRole("link", { name: "Gates" }).click();
  await admin.getByRole("button", { name: "Code for visitors at Main gate" }).click();
  const made = admin.waitForResponse(/\/ask-code$/);
  await admin.getByRole("dialog").getByRole("button", { name: "Make the code" }).click();
  const { token } = (await (await made).json()).data as { token: string };
  await expect(admin.getByRole("img", { name: "QR code for visitors at Main gate" })).toBeVisible();
  await inspect(admin, "gate-poster");
  await admin.getByRole("button", { name: "Back to the gates" }).click();
  await expect(admin.getByText("Visitors can scan a code here")).toBeVisible();
  await inspect(admin, "gates-with-code");

  const guard = await (await browser.newContext(tabletSize)).newPage();
  await startShift(guard);
  // A visitor has no login. The phone shows only where they are.
  const visitor = await (await browser.newContext(phoneSize)).newPage();
  await visitor.goto("/ask#short");
  await expect(visitor.getByText("This code is not complete.")).toBeVisible();
  await visitor.goto("about:blank");
  await visitor.goto(`/ask#${token}`);
  await expect(visitor.getByRole("heading", { name: "Lakeview Residency" })).toBeVisible();
  await visitor.getByRole("button", { name: "Ask the home" }).click();
  await expect(visitor.getByText("This is required.").first()).toBeVisible();
  await inspect(visitor, "phone-gate-ask");
  const ask = async (name: string, home: string) => {
    await visitor.getByLabel("Your name").fill(name);
    await visitor.getByLabel("Number of the home").fill(home);
    await visitor.getByRole("button", { name: "Ask the home" }).click();
    await expect(visitor.getByRole("heading", { name: "Now go to the guard" })).toBeVisible();
  };
  // A home that does not exist gets the same answer.
  await ask("Nobody Known", "Z-999");
  await inspect(visitor, "phone-gate-ask-done");
  await visitor.getByRole("button", { name: "Ask another home" }).click();
  await ask("Farah Friend", "b 201");

  await expect(guard.getByText("Farah Friend", { exact: true }).first()).toBeVisible(news);
  await expect(guard.getByText("Asked by scanning the code.")).toBeVisible();
  await expect(guard.getByText("Nobody Known")).toHaveCount(0);
  await expect(guard.getByRole("button", { name: "Let in Farah Friend" })).toHaveCount(0);
  await inspect(guard, "tablet-asked");

  const host = await hostPhone(browser);
  await expect(host.getByText("What they entered is not checked.")).toBeVisible();
  await inspect(host, "phone-waiting-scan");
  await host.getByRole("button", { name: "Let in Farah Friend", exact: true }).click();
  await expect(host.getByText("The gate lets Farah Friend in.")).toBeVisible();
  await guard.getByRole("button", { name: "Let in Farah Friend" }).click(news);
  await guard.getByRole("dialog").getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("Farah Friend came in.")).toBeVisible();
  await endShift(guard);

  await admin.getByRole("button", { name: "Turn the code off at Main gate" }).click();
  await admin.getByRole("dialog").getByRole("button", { name: "Turn it off" }).click();
  await expect(admin.getByText("The code no longer works.")).toBeVisible();
  await visitor.reload();
  await expect(visitor.getByText("This code is no longer in use.")).toBeVisible();
});

test("household help, parcels, incidents and people who are not let in", async ({ browser }) => {
  const host = await hostPhone(browser);
  await go(host, "Household help");
  await host.getByRole("button", { name: "Add someone" }).click();
  const hostDialog = host.getByRole("dialog");
  await hostDialog.getByLabel("Name", { exact: true }).fill("Mina Maid");
  await inspect(host, "phone-add-helper");
  await hostDialog.getByRole("button", { name: "Make a code" }).click();
  const digits = await hostDialog.getByText(/^\d{3} \d{3}$/).innerText();
  await hostDialog.getByRole("button", { name: "Done" }).click();
  await inspect(host, "phone-helpers");

  const guard = await (await browser.newContext(tabletSize)).newPage();
  await startShift(guard);
  const dialog = guard.getByRole("dialog");
  await enter(guard, digits);
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("Mina Maid came in.")).toBeVisible();
  await host.getByRole("link", { name: "Mina Maid" }).click();
  await expect(host.getByText(/^Inside since/)).toBeVisible();
  await inspect(host, "phone-helper");

  await guard.getByRole("button", { name: "Take in a parcel" }).click();
  await dialog.getByLabel("Going to").fill("B-201");
  await dialog.getByRole("button", { name: /B-201/ }).click();
  await dialog.getByLabel("Delivered by").fill("Blue Courier");
  await inspect(guard, "tablet-parcel");
  await dialog.getByRole("button", { name: "Take in parcel" }).click();
  await expect(guard.getByText("The parcel for B-201 is here.")).toBeVisible();
  await go(host, "Home");
  await host.getByRole("link", { name: "1 parcel waits for you at the gate" }).click();
  await expect(host.getByRole("row", { name: /Blue Courier/ })).toBeVisible();
  await inspect(host, "phone-parcels");
  await guard.getByRole("button", { name: "Hand over the parcel for B-201" }).click();
  await dialog.getByLabel("Who takes it").fill("Hema Host");
  await dialog.getByRole("button", { name: "Hand over" }).click();
  await expect(guard.getByText("The parcel for B-201 was handed over.")).toBeVisible();

  await guard.getByRole("button", { name: "Report an incident" }).click();
  await dialog.getByLabel("In a few words").fill("Glass on the path");
  await dialog.getByLabel("What happened").fill("A bottle broke in front of the main gate.");
  await inspect(guard, "tablet-report");
  await dialog.getByRole("button", { name: "Report", exact: true }).click();
  await expect(guard.getByText("The incident was reported.")).toBeVisible();
  await go(guard, "Incidents");
  await expect(guard.getByRole("link", { name: "Glass on the path" })).toBeVisible();

  const supervisor = await (await browser.newContext()).newPage();
  await signIn(supervisor, "supervisor@example.com");
  await go(supervisor, "Incidents");
  await inspect(supervisor, "incidents");
  await supervisor.getByRole("link", { name: "Glass on the path" }).click();
  await supervisor.getByRole("button", { name: "Add a note" }).click();
  await supervisor.getByLabel("What was done or found").fill("Swept.");
  await supervisor.getByLabel("Afterwards it is").selectOption("Closed");
  await supervisor.getByRole("dialog").getByRole("button", { name: "Add note" }).click();
  await expect(supervisor.getByText("Swept.")).toBeVisible();
  await inspect(supervisor, "incident");
  await go(guard, "Messages");
  await expect(async () => {
    await guard.reload();
    await expect(guard.getByRole("link", { name: /news about an incident/ })).toBeVisible();
  }).toPass({ timeout: 15_000 });
  await guard.getByRole("link", { name: /news about an incident/ }).click();
  await expect(guard.getByText("Swept.")).toBeVisible();

  await go(supervisor, "Not let in");
  await supervisor.getByRole("button", { name: "Add someone" }).click();
  await supervisor.getByLabel("Name").fill("Ravi Rowdy");
  await supervisor.getByLabel("Reason").fill("Threatened a guard");
  await supervisor.getByRole("button", { name: "Add to the list" }).click();
  await expect(supervisor.getByText(/Enter a phone number or a vehicle/)).toBeVisible();
  await supervisor.getByLabel("Vehicle").fill("KA 01 X 9");
  await supervisor.getByRole("button", { name: "Add to the list" }).click();
  await expect(supervisor.getByRole("row", { name: /Ravi Rowdy/ })).toBeVisible();
  await inspect(supervisor, "blocklist");
  await go(guard, "Gate");
  await guard.getByRole("button", { name: "Visitor without a code" }).click();
  await dialog.getByLabel("Going to").fill("B-201");
  await dialog.getByRole("button", { name: /B-201/ }).click();
  await dialog.getByLabel("Name or company").fill("Ravi");
  await dialog.getByLabel("Vehicle (optional)").fill("ka01x9");
  await dialog.getByRole("button", { name: "Ask the household" }).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  await expect(dialog.getByText("Threatened a guard")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await go(supervisor, "Household help");
  await supervisor.getByRole("link", { name: "Mina Maid" }).click();
  await supervisor.getByRole("button", { name: "Stop letting in" }).click();
  await supervisor.getByLabel("Reason").fill("Lost code used by a stranger");
  await supervisor.getByRole("dialog").getByRole("button", { name: "Stop letting in" }).click();
  await expect(supervisor.getByText("The gate no longer lets Mina Maid in.")).toBeVisible();
  await inspect(supervisor, "helper");
  await go(supervisor, "Visitors");
  await inspect(supervisor, "visitors");
  await go(supervisor, "Parcels");
  await inspect(supervisor, "parcels");
  await endShift(guard);
});

test("a group and workers come in one after the other", async ({ browser }) => {
  test.setTimeout(150_000);
  const host = await hostPhone(browser);
  const band = await invite(host, "Wedding band", false, ["Asha Singer", "Binu Drummer"]);

  // The home enters its work, and the office says at which hours and whether.
  await go(host, "Renovation work");
  await host.getByRole("button", { name: "Enter work" }).click();
  const asks = host.getByRole("dialog");
  await asks.getByLabel("What is done").fill("New bathroom");
  const today = await asks.getByLabel("First day").getAttribute("min");
  await asks.getByLabel("First day").fill(today!);
  await asks.getByLabel("Last day").fill(today!);
  await asks.getByLabel("Names of the workers").fill("Mohan Mason\nmohan mason");
  await asks.getByRole("button", { name: "Ask the office" }).click();
  await expect(asks.getByText(/is there twice/)).toBeVisible();
  await inspect(host, "phone-work-enter");
  await asks.getByLabel("Names of the workers").fill("Mohan Mason\nPriya Plumber");
  await asks.getByRole("button", { name: "Ask the office" }).click();
  await expect(host.getByRole("heading", { level: 1, name: "New bathroom" })).toBeVisible();
  await expect(host.getByText("Waits for the office")).toBeVisible();

  const office = await (await browser.newContext()).newPage();
  const dialog = office.getByRole("dialog");
  await signIn(office, "secretary@example.com");
  await go(office, "Renovation work");
  await expect(office.getByText(/^Work is allowed at these times/)).toBeVisible();
  await office.getByRole("button", { name: "Hours for work" }).click();
  await dialog.getByLabel("From this time").fill("00:00");
  await dialog.getByLabel("Until this time").fill("23:59");
  await dialog.getByLabel("Sunday").check();
  await inspect(office, "work-hours");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(office.getByText(/Every day, 00:00 to 24:00/)).toBeVisible();
  await office.getByLabel("Only what waits or is going on").check();
  await expect(office.getByRole("link", { name: /^New bathroom/ })).toBeVisible();
  await inspect(office, "works");
  await office.getByRole("link", { name: /^New bathroom/ }).click();
  await office.getByRole("button", { name: "Allow the work" }).click();
  await dialog.getByLabel(/^What the home has to keep to/).fill("No drilling before ten.");
  await inspect(office, "work-allow");
  await dialog.getByRole("button", { name: "Allow the work" }).click();
  await expect(office.getByText(/^The work is allowed\./)).toBeVisible();
  await host.reload();
  await expect(host.getByText("The office writes: No drilling before ten.")).toBeVisible();
  await expect(host.getByText("Priya Plumber")).toBeVisible();
  await inspect(host, "phone-work");

  const guard = await (await browser.newContext(tabletSize)).newPage();
  await startShift(guard);
  const gate = guard.getByRole("dialog");
  await enter(guard, band.digits);
  await expect(gate.getByText("Who has come?")).toBeVisible();
  await gate.getByRole("button", { name: "Let in" }).click();
  await expect(gate.getByText("Tick at least one name.")).toBeVisible();
  await gate.getByLabel("Asha Singer").check();
  await inspect(guard, "tablet-group");
  await gate.getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("One person of “Wedding band” came in.")).toBeVisible();
  // The other one comes later, with the same code.
  await enter(guard, band.token);
  await expect(gate.getByLabel("Asha Singer")).toHaveCount(0);
  await gate.getByLabel("Binu Drummer").check();
  await gate.getByRole("button", { name: "Let in" }).click();
  await expect(gate).toHaveCount(0);
  await enter(guard, band.token);
  await gate.getByRole("button", { name: "Tick all" }).click();
  await gate.getByRole("button", { name: "Record exit" }).click();
  await expect(guard.getByText("2 people of “Wedding band” left.")).toBeVisible();
  await enter(guard, band.digits);
  await expect(guard.getByText(/has been used/)).toBeVisible();

  // Workers need no code.
  const works = guard.getByRole("region", { name: "Renovation work today" });
  await expect(works.getByText(/Mohan Mason, Priya Plumber/)).toBeVisible();
  await inspect(guard, "tablet-works");
  await works.getByRole("button", { name: /^In or out ?: B-201, New bathroom/ }).click();
  await gate.getByLabel("Mohan Mason").check();
  await gate.getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("One person of “New bathroom” came in.")).toBeVisible();
  await guard.getByRole("button", { name: "Record exit of New bathroom" }).click();
  await gate.getByLabel("Mohan Mason").check();
  await gate.getByRole("button", { name: "Record exit" }).click();
  await expect(guard.getByText("One person of “New bathroom” left.")).toBeVisible();
  await endShift(guard);

  await host.reload();
  await expect(host.getByRole("heading", { name: "When workers came" })).toBeVisible();
  await host.getByRole("button", { name: "The work is finished" }).click();
  await asks.getByRole("button", { name: "It is finished" }).click();
  await expect(host.getByText(/^The work is finished\./)).toBeVisible();
  await go(host, "Visitors");
  await host.getByRole("link", { name: "Wedding band" }).first().click();
  await expect(host.getByText("Names of the group")).toBeVisible();
  await inspect(host, "phone-group-visit");
});

test("a gate goes on without a connection, and nothing is lost or left behind", async ({
  browser,
}) => {
  const host = await hostPhone(browser);
  const known = await invite(host, "Olga Offline");
  const team = await invite(host, "Cricket team", false, ["Ravi", "Sunil"]);

  // A supervisor prepares the device.
  const context = await browser.newContext(tabletSize);
  const page = await context.newPage();
  await signIn(page, "supervisor@example.com");
  await go(page, "Gates");
  await page.getByRole("button", { name: "Use this device here at Main gate" }).click();
  await page.getByLabel("Name of the device").fill("Tablet 1");
  await inspect(page, "tablet-register");
  await page.getByRole("dialog").getByRole("button", { name: "Use this device" }).click();
  await expect(page.getByRole("row", { name: /Tablet 1/ })).toContainText("This device");
  await inspect(page, "tablet-gates");
  await page.getByRole("button", { name: "Menu" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login/);

  await startShift(page);
  await expect(page.getByText(/Without a connection this device can go on until/)).toBeVisible();
  const unknown = await invite(host, "Late Guest");

  await context.setOffline(true);
  await page.getByRole("link", { name: "Go on without a connection" }).click();
  await expect(page.getByText("Working without a connection")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "Main gate" })).toBeVisible();
  const dialog = page.getByRole("dialog");
  await enter(page, known.token);
  await expect(dialog.getByRole("heading", { name: "Olga Offline" })).toBeVisible();
  await inspect(page, "tablet-offline-checked");
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(page.getByText("1 entry waits to be sent.")).toBeVisible();
  // It survives a restart of the browser tab.
  await page.reload();
  await expect(page.getByText("1 entry waits to be sent.")).toBeVisible();
  await enter(page, known.token);
  await dialog.getByRole("button", { name: "Record exit" }).click();
  await dialog.getByRole("button", { name: "Record exit" }).click();
  await expect(page.getByText("Olga Offline left.")).toBeVisible();
  await enter(page, known.token);
  await expect(dialog.getByText(/has been used at this gate/)).toBeVisible();
  await dialog.getByRole("button", { name: "Close" }).click();
  await expect(dialog).toHaveCount(0);
  // Made after the last connection.
  await enter(page, unknown.token);
  await expect(dialog.getByText(/This device does not know the code/)).toBeVisible();
  await dialog.getByRole("button", { name: "Let in with a reason" }).click();
  await dialog.getByLabel("Who").fill("Late Guest");
  await dialog.getByLabel("Reason").fill("Showed the message of the host");
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(page.getByText("3 entries wait to be sent.")).toBeVisible();
  await inspect(page, "tablet-offline");

  // Nothing about people can be read from what the browser stored.
  const stored = await page.evaluate(async () => {
    const db = await new Promise<IDBDatabase>((resolve) => {
      const request = indexedDB.open("communityos-gate");
      request.onsuccess = () => resolve(request.result);
    });
    const read = (name: string) =>
      new Promise<unknown[]>((resolve) => {
        const request = db.transaction(name).objectStore(name).getAll();
        request.onsuccess = () => resolve(request.result);
      });
    const text = (value: unknown): string =>
      value instanceof ArrayBuffer
        ? new TextDecoder().decode(value)
        : value && typeof value === "object" && !(value instanceof CryptoKey)
          ? Object.values(value).map(text).join(" ")
          : String(value);
    return [await read("shift"), await read("events")].map(text).join(" ");
  });
  expect(stored.length).toBeGreaterThan(500);
  expect(stored).not.toContain("Olga");
  expect(stored).not.toContain("B-201");

  // A group is ticked off by name here too.
  await enter(page, team.token);
  await dialog.getByLabel("Ravi").check();
  await inspect(page, "tablet-offline-group");
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(page.getByText(/^Cricket team came in/)).toBeVisible();
  await enter(page, team.token);
  await expect(dialog.getByLabel("Sunil")).toBeVisible();
  await expect(dialog.getByLabel("Ravi")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await context.setOffline(false);
  await page.getByRole("link", { name: "Go back to the gate and send what was recorded" }).click();
  await expect(page.getByText(/recorded without a connection broke a rule/)).toBeVisible();
  await expect(page.getByText(/Everything is sent/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Record exit of Late Guest" })).toBeVisible();
  await inspect(page, "tablet-back");
  await page.getByRole("button", { name: "Record exit of Cricket team" }).click();
  await dialog.getByLabel("Ravi").check();
  await dialog.getByRole("button", { name: "Record exit" }).click();
  await expect(page.getByText("One person of “Cricket team” left.")).toBeVisible();
  // Whoever signs out leaves nothing behind either, and can go on later.
  expect(await keptOn(page)).toEqual([1, 0]);
  await page.getByRole("button", { name: "Menu" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login/);
  expect(await keptOn(page)).toEqual([0, 0]);
  await signIn(page, "guard@example.com");
  await expect(page.getByText(/Everything is sent/)).toBeVisible();
  expect(await keptOn(page)).toEqual([1, 0]);
  await endShift(page);
  expect(await keptOn(page)).toEqual([0, 0]);

  const supervisor = await (await browser.newContext()).newPage();
  await signIn(supervisor, "supervisor@example.com");
  await go(supervisor, "Gate log");
  await expect(supervisor.getByText(/Recorded on Tablet 1 without a connection/)).toBeVisible();
  await expect(supervisor.getByRole("button", { name: "Review Late Guest" })).toBeVisible();
  await go(supervisor, "Gates");
  await supervisor.getByRole("button", { name: "Withdraw Tablet 1" }).click();
  await supervisor.getByRole("button", { name: "Withdraw device" }).click();
  await expect(supervisor.getByText("Tablet 1 was withdrawn.")).toBeVisible();
  // The device learns it with the next shift, and says so.
  await page.getByRole("button", { name: "Main gate" }).click();
  await expect(page.getByText(/A supervisor has withdrawn this device/)).toBeVisible();
  await endShift(page);
});

test("a guard of another gate cannot work at the main gate", async ({ page }) => {
  await signIn(page, "guard.back@example.com");
  await expect(page.getByRole("button", { name: "Back gate" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Main gate" })).toHaveCount(0);
  await page.goto("/visitors");
  await expect(page.getByRole("heading", { level: 1, name: "Visitors" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Olga Offline" })).toHaveCount(0);
});

test("a guard marks who came to a booked place", async ({ browser }) => {
  const clock = { hour: "2-digit", hourCycle: "h23", timeZone: "Asia/Kolkata" } as const;
  test.skip(
    new Date().toLocaleTimeString("en-GB", clock) === "23",
    "The booking of the next hour is already one of tomorrow.",
  );
  const guard = await (await browser.newContext(tabletSize)).newPage();
  await startShift(guard);
  const places = guard.getByRole("region", { name: "Booked places today" });
  await expect(places.getByText("A-101, Reading room", { exact: true })).toBeVisible();
  await inspect(guard, "tablet-places-today");
  await places.getByRole("button", { name: /^They came ?: A-101/ }).click();
  await expect(places.getByText("Came", { exact: true })).toBeVisible();
  await endShift(guard);

  // The home sees it, and the office can correct it.
  const manoj = await (await browser.newContext()).newPage();
  await signIn(manoj, "maintenance@example.com");
  await go(manoj, "Shared places");
  await manoj
    .getByRole("navigation", { name: "Shared places" })
    .getByRole("link", { name: "Bookings" })
    .click();
  await manoj
    .getByRole("listitem")
    .filter({ hasText: "A-101, 2 people" })
    .getByRole("link", { name: "Reading room" })
    .click();
  await expect(manoj.getByText("Did they come?")).toBeVisible();
  await inspect(manoj, "place-booking-came");
});

test("a pass with a new code each day shows the code of today", async ({ browser }) => {
  const host = await hostPhone(browser);
  await go(host, "Visitors");
  await host.getByRole("button", { name: "Invite a visitor" }).click();
  const dialog = host.getByRole("dialog");
  await dialog.getByLabel("Name of the visitor").fill("Dora Daily");
  await expect(dialog.getByLabel("New code each day")).toHaveCount(0);
  await dialog.getByLabel("How often").selectOption("Several visits");
  const day = await dialog.getByLabel("From", { exact: true }).inputValue();
  await dialog.getByLabel("Until", { exact: true }).fill(day);
  await dialog.getByLabel("New code each day").check();
  await inspect(host, "phone-invite-daily");
  await dialog.getByRole("button", { name: "Make a code" }).click();
  await expect(dialog.getByRole("heading", { name: "Link for Dora Daily" })).toBeVisible();
  await expect(dialog.getByRole("img")).toHaveCount(0);
  await inspect(host, "phone-code-daily");
  await dialog.getByRole("button", { name: "Send to Dora Daily" }).click();
  await expect(dialog.getByText("The message was copied.")).toBeVisible();
  const link = (await host.evaluate(() => navigator.clipboard.readText())).match(/http\S+/)![0];
  await dialog.getByRole("button", { name: "Done" }).click();

  const visitor = await (await browser.newContext(phoneSize)).newPage();
  await visitor.goto(link);
  await expect(visitor.getByRole("img", { name: "QR code for the gate" })).toBeVisible();
  const digits = await visitor.getByText(/^\d{3} \d{3}$/).innerText();
  await inspect(visitor, "phone-pass-today");

  const guard = await (await browser.newContext(tabletSize)).newPage();
  await startShift(guard);
  // The link alone opens nothing at the gate.
  await enter(guard, link.split("#")[1]!);
  await expect(guard.getByText(/This code is not (known|valid)|unknown/i)).toBeVisible();
  await enter(guard, digits);
  await guard.getByRole("dialog").getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("Dora Daily came in.")).toBeVisible();
  await guard.getByRole("button", { name: "Record exit of Dora Daily" }).click();
  await guard.getByRole("dialog").getByRole("button", { name: "Record exit" }).click();
  await expect(guard.getByText("Dora Daily left.")).toBeVisible();
  await endShift(guard);

  await host.getByRole("link", { name: "Dora Daily" }).first().click();
  await expect(host.getByText("New code each day")).toBeVisible();
  await host.getByRole("button", { name: "Make a new link" }).click();
  await dialog.getByRole("button", { name: "Make a new link" }).click();
  await expect(dialog.getByRole("heading", { name: "Link for Dora Daily" })).toBeVisible();
  await dialog.getByRole("button", { name: "Done" }).click();
  await visitor.reload();
  await expect(visitor.getByText(/This link no longer works/)).toBeVisible();
});

test("a home notes the pay of its help", async ({ browser }) => {
  const host = await (await browser.newContext(phoneSize)).newPage();
  await signIn(host, "resident@example.com");
  await host.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await expect(host.getByRole("heading", { level: 1, name: /^Hello/ })).toBeVisible();
  await go(host, "Household help");
  await host.getByRole("link", { name: "Lakshmi" }).first().click();
  await host.getByRole("link", { name: /^Days and pay/ }).click();
  await expect(host.getByRole("heading", { level: 1, name: "Pay of Lakshmi" })).toBeVisible();
  await expect(host.getByText("You have not entered a wage for this month yet.")).toBeVisible();
  const dialog = host.getByRole("dialog");
  await host.getByRole("button", { name: "Enter the wage" }).click();
  await dialog.getByLabel("You pay").selectOption("for each day of work");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog.getByText("Enter more than zero.")).toBeVisible();
  await dialog.getByLabel("Amount in INR").fill("300");
  await inspect(host, "phone-helper-wage");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(host.getByText(/₹300.00 for each day of work/)).toBeVisible();

  const first = host.getByRole("region", { name: "Days of work" }).getByRole("button").first();
  const worked = await first.getAttribute("aria-pressed");
  await first.click();
  await expect(first).toHaveAttribute("aria-pressed", worked === "true" ? "false" : "true");

  await host.getByRole("button", { name: "Add or take off something" }).click();
  await dialog.getByLabel("This month they get").selectOption("more, such as a gift or extra work");
  await dialog.getByLabel("Amount in INR").fill("500");
  await dialog.getByLabel("What for (optional)").fill("Festival");
  await inspect(host, "phone-helper-change");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(host.getByText("₹500.00 more this month: Festival")).toBeVisible();

  await host.getByRole("button", { name: "Note a payment" }).click();
  await dialog.getByLabel("Amount in INR").fill("200");
  await dialog.getByLabel("Note (optional)").fill("Cash");
  await inspect(host, "phone-helper-paid");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(host.getByText("The payment was noted.")).toBeVisible();
  await inspect(host, "phone-helper-pay");
  await host.getByRole("button", { name: "Remove ₹200.00" }).click();
  await dialog.getByRole("button", { name: "Remove" }).click();
  await expect(host.getByText("Nothing is noted yet.")).toBeVisible();

  // Entered by mistake.
  await host.getByRole("button", { name: "Remove the wage" }).click();
  await expect(dialog.getByText(/^₹300.00 since/)).toBeVisible();
  await dialog.getByRole("button", { name: "Remove" }).click();
  await expect(host.getByText("You have not entered a wage for this month yet.")).toBeVisible();

  // The office sees the helper, and nothing about the pay.
  const address = new URL(host.url()).pathname;
  const office = await (await browser.newContext()).newPage();
  await signIn(office, "supervisor@example.com");
  await expect(office.getByRole("heading", { level: 1, name: /^Hello/ })).toBeVisible();
  await office.goto(address);
  await expect(office.getByText(/does not exist or you cannot see it/)).toBeVisible();

  // What was noted stays when somebody no longer works here.
  await go(host, "Household help");
  await host.getByRole("button", { name: "Add someone" }).click();
  await dialog.getByLabel("Name").fill("Geeta");
  await dialog.getByRole("button", { name: "Make a code" }).click();
  await dialog.getByRole("button", { name: "Done" }).click();
  await host.getByRole("link", { name: "Geeta" }).click();
  await host.getByRole("button", { name: /^No longer works here/ }).click();
  await dialog.getByRole("button").last().click();
  await expect(dialog).toBeHidden();
  await go(host, "Household help");
  const before = host.getByRole("region", { name: "Worked for you before" });
  await expect(before.getByText("Geeta", { exact: true })).toBeVisible();
  await inspect(host, "phone-helpers-before");
  await before.getByRole("link", { name: /^Days and pay/ }).click();
  await expect(host.getByRole("heading", { level: 1, name: "Pay of Geeta" })).toBeVisible();
});
