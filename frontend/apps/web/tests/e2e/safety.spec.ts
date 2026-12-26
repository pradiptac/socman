import type { Browser, Page } from "@playwright/test";

import { expect, film, inspect, signIn, test, turnOnTwoStep } from "./kit";

// One after the other: they share the gate of Palm Grove. Its alarms sound for nobody in other files.
test.describe.configure({ mode: "serial" });
test.setTimeout(90_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const tablet = { viewport: { width: 820, height: 1180 }, hasTouch: true };

async function as(browser: Browser, name: string, size: object = phone) {
  const page = await (await browser.newContext(size)).newPage();
  await signIn(page, `palm.${name}@example.com`);
  await expect(page.locator("#content")).toBeVisible();
  return page;
}

async function atGate(browser: Browser, name = "guard", gate = "Palm gate") {
  const page = await as(browser, name, tablet);
  const start = page.getByRole("button", { name: gate, exact: true });
  const working = page.getByRole("button", { name: "End shift" });
  await expect(start.or(working)).toBeVisible();
  if (await start.isVisible()) await start.click();
  await expect(working).toBeVisible();
  return page;
}

const row = (page: Page, text: string) =>
  page.getByRole("listitem").or(page.getByRole("row")).filter({ hasText: text });

async function chooseUnit(page: Page, label: string) {
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(label).fill("P-102");
  await dialog.getByRole("button", { name: /^P-102/ }).click();
}

test("the office prepares numbers, parking places and a desk", async ({ page }) => {
  await signIn(page, "palm.office@example.com");
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "Safety", exact: true }).click();
  await page.getByRole("button", { name: "Change numbers and rules" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Numbers to call in an emergency").fill("Ambulance");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog.getByText(/^Write a name, a colon and the number/)).toBeVisible();
  await dialog
    .getByLabel("Numbers to call in an emergency")
    .fill("All emergencies: 112\nLift company: +91 80 5550 1234");
  await dialog.getByLabel("After how many hours a visitor stays too long").fill("6");
  await inspect(page, "safety-settings");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("The numbers and rules were saved.")).toBeVisible();
  await expect(page.getByRole("link", { name: "+91 80 5550 1234 Lift company" })).toBeVisible();
  await expect(page.getByText("too long after 6 hours")).toBeVisible();
  await inspect(page, "safety-office");

  await page.getByRole("link", { name: "Parking", exact: true }).click();
  await page.getByRole("button", { name: "Add places" }).click();
  await dialog.getByLabel("Names of the places").fill("P3, P4");
  await inspect(page, "parking-add");
  await dialog.getByRole("button", { name: "Add places" }).click();
  await expect(page.getByText("2 places were added.")).toBeVisible();
  await page.getByRole("button", { name: "Change P3" }).click();
  await dialog.getByLabel("For whom").selectOption("A unit");
  await dialog.getByLabel("Unit", { exact: true }).fill("P-102");
  await dialog.getByRole("button", { name: /^P-102/ }).click();
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(row(page, "P3")).toContainText("P-102");
  await inspect(page, "parking");

  await page.getByRole("link", { name: "Gates", exact: true }).click();
  await expect(page.getByText("Desk of Palm Court")).toBeVisible();
  await page.getByRole("button", { name: /^Change.*Palm Court desk/ }).click();
  await expect(dialog.getByLabel("Where it is")).toHaveValue(/./);
  await inspect(page, "gate-change");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  // The desk stays a desk.
  await expect(page.getByText("Changes saved.")).toBeVisible();
  await expect(page.getByText("Desk of Palm Court")).toBeVisible();
});

test("an alarm reaches the guard, and the household sees who comes", async ({ browser }) => {
  const guard = await atGate(browser);
  const host = await as(browser, "host");
  await inspect(host, "phone-home-emergency");
  await host.getByRole("link", { name: "Emergency: call or raise an alarm" }).click();
  await expect(host.getByRole("link", { name: "112 All emergencies" })).toBeVisible();
  await inspect(host, "phone-safety");
  await host.getByRole("button", { name: "Somebody is ill or hurt" }).click();
  await host.getByLabel("More about the place (optional)").fill("Bedroom");
  await inspect(host, "phone-alarm-raise");
  await host.getByRole("button", { name: "Raise the alarm" }).click();
  await expect(host.getByText("Nobody is on the way yet.")).toBeVisible();
  await inspect(host, "phone-alarm-waiting");

  const alarm = guard.getByRole("link", { name: /^Alarm: Somebody is ill or hurt/ });
  await expect(alarm).toContainText("P-102");
  await expect(alarm).toContainText("Nobody is on the way yet.");
  await inspect(guard, "tablet-alarm-banner");
  await alarm.click();
  await expect(guard.getByText("The person waits to hear that somebody comes.")).toBeVisible();
  await expect(guard.getByRole("heading", { name: "People to call about this" })).toBeHidden();
  await guard.getByRole("button", { name: "I am going there" }).click();
  await expect(guard.getByText("You are on the way.")).toBeVisible();
  await expect(guard.getByRole("heading", { name: "People to call about this" })).toBeVisible();
  await inspect(guard, "tablet-alarm-answered");
  await expect(host.getByRole("status").getByText("Girish Guard is on the way.")).toBeVisible();

  await host.getByRole("button", { name: "It was a mistake" }).click();
  await host.getByRole("dialog").getByRole("button", { name: "It was a mistake" }).click();
  await expect(host.getByText("Thank you. A guard still looks in on you.")).toBeVisible();
  // Saying so does not end it.
  await expect(guard.getByText("said that it was a mistake")).toBeVisible();
  await guard.getByRole("button", { name: "End the alarm" }).click();
  await expect(
    guard.getByText("Speak to the person yourself, and alone if you can."),
  ).toBeVisible();
  await guard.getByLabel("What you found and did").fill("Everybody is well. I spoke to them.");
  await inspect(guard, "tablet-alarm-end");
  await guard.getByRole("dialog").getByRole("button", { name: "End the alarm" }).click();
  await expect(host.getByText("This alarm has ended")).toBeVisible();
  await expect(guard.getByText("The alarm has ended.", { exact: true })).toBeVisible();
  await guard.goto("/gate");
  await expect(guard.getByRole("heading", { name: "Things that leave" })).toBeVisible();
  await expect(alarm).toBeHidden();
});

test("a parent is told when a child leaves alone", async ({ browser }) => {
  const host = await as(browser, "host");
  await host.goto("/safety");
  await expect(host.getByText("This is not turned on for any child.")).toBeVisible();
  await host.getByRole("button", { name: "Add a child" }).click();
  const dialog = host.getByRole("dialog");
  await dialog.getByLabel("What the child is called").fill("Meenu");
  await dialog.getByRole("button", { name: "Turn on" }).click();
  await expect(dialog.getByText("Only a parent or guardian can turn this on.")).toBeVisible();
  await dialog.getByLabel("I am a parent or guardian of this child.").check();
  await inspect(host, "phone-child-add");
  await dialog.getByRole("button", { name: "Turn on" }).click();
  await expect(host.getByText("You are told when Meenu leaves alone.")).toBeVisible();

  const guard = await atGate(browser);
  await guard.getByRole("button", { name: "A child leaves alone" }).click();
  await chooseUnit(guard, "Unit of the child");
  await expect(guard.getByRole("button", { name: "Meenu leaves" })).toBeVisible();
  await inspect(guard, "tablet-child");
  await guard.getByRole("button", { name: "Meenu leaves" }).click();
  await expect(guard.getByText("The household was told that Meenu left.")).toBeVisible();

  // The worker sends the message a moment later.
  await expect(async () => {
    await host.goto("/messages");
    await expect(
      host.getByText("A child of your household has left alone through Palm gate").first(),
    ).toBeVisible({ timeout: 1_000 });
  }).toPass({ timeout: 20_000 });
  await host.goto("/safety");
  await expect(host.getByText(/^Left alone: .*Palm gate$/)).toBeVisible();
  await inspect(host, "phone-children");
  await host.getByRole("button", { name: "Turn off for Meenu" }).click();
  await dialog.getByRole("button", { name: "Turn off" }).click();
  await expect(host.getByText("This is not turned on for any child.")).toBeVisible();
});

test("a tanker comes, parks and is looked up", async ({ browser }) => {
  const guard = await atGate(browser);
  const dialog = guard.getByRole("dialog");
  await guard.getByRole("button", { name: "Someone for the society" }).click();
  await dialog.getByLabel("Name or company").fill("Jal Tankers");
  await dialog.getByLabel("Vehicle (optional)").fill("KA 51 T 9000");
  await inspect(guard, "tablet-for-society");
  await dialog.getByRole("button", { name: "Let in" }).click();
  await expect(row(guard, "Jal Tankers")).toContainText("The society");

  await guard.getByRole("button", { name: "Parking for Jal Tankers" }).click();
  await expect(dialog.getByText("2 of 2 places for visitors are free.")).toBeVisible();
  await dialog.getByLabel("Place").selectOption("V1");
  await inspect(guard, "tablet-park");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(row(guard, "Jal Tankers")).toContainText("parks at V1");

  await guard.getByRole("button", { name: "Whose vehicle is this?" }).click();
  await dialog.getByLabel("Number of the vehicle").fill("ka03 mn 4567");
  await dialog.getByRole("button", { name: "Look up" }).click();
  await expect(dialog.getByText("Harini Host")).toBeVisible();
  await expect(dialog.getByText("Their parking place: P3")).toBeVisible();
  await inspect(guard, "tablet-vehicle");
  await dialog.getByRole("button", { name: "Look up another" }).click();
  await dialog.getByLabel("Number of the vehicle").fill("KA51T9000");
  await dialog.getByRole("button", { name: "Look up" }).click();
  await expect(dialog.getByText("Parks at V1.")).toBeVisible();
  await dialog.getByRole("button", { name: "Done" }).click();

  await guard.getByRole("button", { name: "Record exit of Jal Tankers" }).click();
  await dialog.getByRole("button", { name: /exit|left/i }).click();
  await expect(row(guard, "Jal Tankers")).toHaveCount(0);
});

test("the desk of a building sees who came in at the gate", async ({ browser }) => {
  const host = await as(browser, "host");
  await host.goto("/visitors");
  await host.getByRole("button", { name: "Invite a visitor" }).click();
  const invitation = host.getByRole("dialog");
  await invitation.getByLabel("Name of the visitor").fill("Aunt Asha");
  await invitation.getByLabel("Stays the night").check();
  await invitation.getByRole("button", { name: "Make a code" }).click();
  await expect(invitation.getByRole("heading", { name: "Code for Aunt Asha" })).toBeVisible();
  const digits = (await invitation.innerText()).match(/\d{3} \d{3}/)![0];

  const check = async (page: Page) => {
    await page.getByRole("textbox", { name: /^Code of the visitor/ }).fill(digits);
    await page.getByRole("button", { name: "Check code" }).click();
  };
  const desk = await atGate(browser, "desk", "Palm Court desk");
  await check(desk);
  await expect(desk.getByText("Send them to the gate.")).toBeVisible();
  const guard = await atGate(browser);
  await check(guard);
  await guard.getByRole("dialog").getByRole("button", { name: "Let in" }).click();
  await expect(guard.getByText("Aunt Asha came in.")).toBeVisible();
  await check(desk);
  await expect(desk.getByText("Aunt Asha is right here: P-102")).toBeVisible();
  await expect(desk.getByRole("button", { name: /^Came by.*Aunt Asha/ })).toBeVisible();
  await inspect(desk, "tablet-tower");
  // Nobody comes in here.
  await expect(desk.getByRole("button", { name: "Visitor without a code" })).toHaveCount(0);
  await desk.getByRole("button", { name: "End shift" }).click();
  await desk.getByRole("dialog").getByRole("button", { name: "End shift" }).click();
  await expect(desk.getByRole("heading", { name: "Start your shift" })).toBeVisible();

  await host.reload();
  const came = host.getByRole("region", { name: "Who came" });
  await came.getByRole("link", { name: "Aunt Asha" }).click();
  await expect(host.getByText("Overnight", { exact: true })).toBeVisible();
  await inspect(host, "phone-visit-overnight");
});

test("a cupboard leaves only when the household agrees", async ({ browser }) => {
  const guard = await atGate(browser);
  const dialog = guard.getByRole("dialog");
  await guard.getByRole("button", { name: "Things leave without a pass" }).click();
  await chooseUnit(guard, "From which unit");
  await dialog.getByLabel("What leaves").fill("1 steel cupboard");
  await dialog.getByLabel("Who takes them").fill("Swift Movers");
  await inspect(guard, "tablet-things-ask");
  await dialog.getByRole("button", { name: "Ask whether they may leave" }).click();
  await expect(row(guard, "1 steel cupboard")).toContainText("Waits for an answer");

  const host = await as(browser, "host");
  await host.getByRole("link", { name: "1 steel cupboard" }).click();
  await expect(host.getByText("Somebody waits at the gate with these.")).toBeVisible();
  await inspect(host, "phone-things");
  await host.getByRole("button", { name: "They may leave" }).click();
  await host.getByRole("dialog").getByRole("button", { name: "They may leave" }).click();
  await expect(host.getByText("May leave", { exact: true })).toBeVisible();

  await guard.getByRole("button", { name: /^They leave.*1 steel cupboard/ }).click();
  await dialog.getByRole("button", { name: "They leave" }).click();
  await expect(guard.getByText("The things have left.")).toBeVisible();

  await host.goto("/material");
  await expect(row(host, "1 steel cupboard")).toContainText("Has left");
  await host.getByRole("button", { name: "Make a pass" }).click();
  await host.getByLabel("What leaves").fill("1 projector");
  await host.getByLabel("Who takes them").fill("Repair Shop");
  await inspect(host, "phone-things-pass");
  await host.getByRole("button", { name: "Make the pass" }).click();
  await expect(row(host, "1 projector")).toContainText("May leave");
  await inspect(host, "phone-things-list");
});

test("a parcel goes only to whoever knows the code", async ({ browser }) => {
  const guard = await atGate(browser);
  const dialog = guard.getByRole("dialog");
  await guard.getByRole("button", { name: "Take in a parcel" }).click();
  await chooseUnit(guard, "Going to");
  await dialog.getByLabel("Delivered by").fill("Blue Dart");
  await dialog.getByRole("button", { name: "Take in parcel" }).click();
  await expect(guard.getByText("The parcel for P-102 is here.")).toBeVisible();

  const host = await as(browser, "host");
  await host.goto("/parcels");
  await host.getByRole("button", { name: "Make a code for Blue Dart" }).click();
  await inspect(host, "phone-parcel-code");
  const made = host.getByRole("dialog");
  await made.getByRole("button", { name: "Make a code" }).click();
  await expect(made.getByText("This code is shown only now.")).toBeVisible();
  const code = (await made.innerText()).match(/\d{3} \d{3}/)![0];
  await made.getByRole("button", { name: "Done" }).click();
  await expect(host.getByText("Only against the code")).toBeVisible();

  await guard.reload();
  await guard.getByRole("button", { name: /^Hand over/ }).click();
  await dialog.getByLabel("Who takes it").fill("Neighbour Nina");
  await dialog.getByLabel("Code").fill(code === "111 111" ? "222222" : "111111");
  await dialog.getByRole("button", { name: "Hand over" }).click();
  await expect(dialog.getByText(/code/i).last()).toBeVisible();
  await inspect(guard, "tablet-parcel-code");
  await dialog.getByLabel("Code").fill(code);
  await dialog.getByRole("button", { name: "Hand over" }).click();
  await expect(guard.getByText("The parcel for P-102 was handed over.")).toBeVisible();
});

test("a guard walks a round and scans a point", async ({ browser, page, playwright }) => {
  await signIn(page, "palm.supervisor@example.com");
  await page.getByRole("link", { name: "Patrols", exact: true }).click();
  await page.getByRole("button", { name: "Add a patrol" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Name").fill("Night round");
  await dialog.getByLabel("When it is due each day (optional)").fill("25:00");
  await dialog.getByRole("button", { name: "Add patrol" }).click();
  await expect(dialog.getByText("Enter times such as 22:00, 01:00.")).toBeVisible();
  await dialog.getByLabel("When it is due each day (optional)").fill("22:00, 1:00");
  await inspect(page, "patrol-add");
  await dialog.getByRole("button", { name: "Add patrol" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Night round" })).toBeVisible();
  const tokens: string[] = [];
  for (const place of ["Pump room", "Terrace"]) {
    await page.getByRole("button", { name: "Add a point" }).click();
    await dialog.getByLabel("Place").fill(place);
    const answer = page.waitForResponse((response) => response.url().endsWith("/points"));
    await dialog.getByRole("button", { name: "Add point" }).click();
    tokens.push((await (await answer).json()).data.token);
    await expect(page.getByRole("img", { name: `QR code for ${place}` })).toBeVisible();
  }
  await inspect(page, "patrol-codes");
  await page.emulateMedia({ media: "print" });
  await expect(page.getByRole("img", { name: "QR code for Terrace" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a point" })).toBeHidden();
  await page.emulateMedia({ media: null });
  // The codes are not shown a second time.
  await page.reload();
  await expect(page.getByRole("button", { name: "Make a new code for Terrace" })).toBeVisible();
  await expect(page.getByRole("img", { name: "QR code for Terrace" })).toHaveCount(0);
  await inspect(page, "patrol-route");

  await atGate(browser);
  const withCamera = await playwright.chromium.launch({
    args: [
      "--use-fake-ui-for-media-stream",
      "--use-fake-device-for-media-stream",
      `--use-file-for-fake-video-capture=${await film(`communityos-patrol:${tokens[0]}`)}`,
    ],
  });
  const guard = await (
    await withCamera.newContext({ ...phone, baseURL: new URL(page.url()).origin })
  ).newPage();
  await signIn(guard, "palm.guard@example.com");
  await expect(guard.getByRole("button", { name: "End shift" })).toBeVisible();
  await guard.goto("/patrol");
  await expect(guard.getByRole("button", { name: /^Start Night round/ })).toBeVisible();
  await inspect(guard, "phone-patrol-start");
  await guard.getByRole("button", { name: /^Start Night round/ }).click();
  await guard.getByRole("button", { name: "Scan the code of a point" }).click();
  await expect(guard.getByText("The point was recorded.")).toBeVisible();
  await expect(row(guard, "Pump room")).toContainText("Scanned");
  await expect(guard.getByText("1 of 2 points so far.")).toBeVisible();
  await inspect(guard, "phone-patrol");
  await guard.getByRole("button", { name: "End the round" }).click();
  await guard.getByLabel("Note (optional)").fill("The terrace was locked.");
  await inspect(guard, "phone-patrol-end");
  await guard.getByRole("dialog").getByRole("button", { name: "End the round" }).click();
  await expect(guard.getByText("The round has ended.")).toBeVisible();
  await withCamera.close();

  await page.goto("/patrols");
  await expect(row(page, "The terrace was locked.")).toContainText("1 of 2 points");
  await inspect(page, "patrols");
  await row(page, "The terrace was locked.").getByRole("link", { name: "Night round" }).click();
  await expect(row(page, "Terrace").last()).toContainText("Not scanned");
  await inspect(page, "patrol-round");
  await page.setViewportSize(phone.viewport);
  await page.goto("/patrols");
  await expect(row(page, "The terrace was locked.")).toBeVisible();
  await inspect(page, "phone-patrols");
});
