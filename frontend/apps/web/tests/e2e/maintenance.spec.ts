import { expect, inspect, signIn, test } from "./kit";

test.setTimeout(90_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const title = "Water comes through the kitchen ceiling";

test("a request goes from a resident to the team and back until it is solved", async ({
  browser,
}) => {
  const resident = await (await browser.newContext(phone)).newPage();
  await signIn(resident, "resident@example.com");
  await resident.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await expect(resident.getByText("Is this solved?")).toBeVisible();
  await resident.getByRole("button", { name: "Menu" }).click();
  await resident.locator("#menu").getByRole("link", { name: "Maintenance" }).click();
  await expect(resident.getByRole("heading", { level: 1, name: "Maintenance" })).toBeVisible();
  await inspect(resident, "phone-maintenance");

  await resident.getByRole("button", { name: "Ask for a repair" }).click();
  const form = resident.getByRole("dialog");
  await form.getByRole("button", { name: "Send request" }).click();
  await expect(form.getByText("Choose what it is about.")).toBeVisible();
  await form.getByLabel("What it is about").selectOption("Water and drains");
  await form.getByLabel("What exactly (optional)").selectOption("Leak from above");
  await form.getByLabel("In a few words").fill(title);
  await form.getByLabel("What is wrong").fill("Since this morning. A bucket stands under it.");
  await form
    .getByLabel("How bad it is")
    .selectOption({ label: "Emergency: danger or damage right now" });
  await expect(form.getByText("phone for help first")).toBeVisible();
  // Only staff are asked about equipment and checklists.
  await expect(form.getByLabel("Equipment (optional)")).toHaveCount(0);
  await form.getByLabel("Which room (optional)").fill("Kitchen");
  await form.getByLabel(/^When and how to reach you/).fill("All day, 98450 00000");
  await form
    .getByLabel("Photos (optional)")
    .setInputFiles([
      { name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("no photo") },
    ]);
  await expect(form.getByText("Choose JPEG or PNG photos.")).toBeVisible();
  const picture = await resident.screenshot({ type: "jpeg" });
  await form
    .getByLabel("Photos (optional)")
    .setInputFiles([{ name: "ceiling.jpg", mimeType: "image/jpeg", buffer: picture }]);
  await inspect(resident, "phone-maintenance-new");
  await form.getByRole("button", { name: "Send request" }).click();
  await expect(resident.getByRole("heading", { level: 1, name: title })).toBeVisible();
  const photo = resident.getByRole("img", { name: "Photo 1 of the problem" });
  await expect(photo).toBeVisible();
  await expect
    .poll(() => photo.evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBeGreaterThan(300);
  await expect(resident.getByText("First reply by")).toBeVisible();
  await expect(resident.getByRole("heading", { name: "Checklist" })).toHaveCount(0);
  await inspect(resident, "phone-maintenance-request");
  await resident.getByRole("button", { name: "Photo 1 of the problem" }).click();
  await expect(resident.getByRole("dialog").getByRole("img")).toBeVisible();
  await resident.getByRole("dialog").getByRole("button", { name: "Close" }).click();
  const address = new URL(resident.url()).pathname;

  // The supervisor of the other team finds nothing of it.
  const other = await (await browser.newContext()).newPage();
  await signIn(other, "electrical@example.com");
  await other.getByRole("link", { name: "Maintenance" }).click();
  await expect(other.getByRole("heading", { level: 1, name: "Work" })).toBeVisible();
  await expect(other.getByText(title)).toHaveCount(0);
  await other.goto(address);
  await expect(other.getByText("This request does not exist or you cannot see it.")).toBeVisible();
  await other.close();

  const supervisor = await (await browser.newContext()).newPage();
  await signIn(supervisor, "plumbing@example.com");
  await expect(supervisor.getByText(/for nobody yet/)).toBeVisible();
  await supervisor.getByRole("link", { name: "Maintenance work" }).click();
  await expect(supervisor.getByRole("heading", { name: /^Nobody has it yet/ })).toBeVisible();
  await inspect(supervisor, "maintenance-work");
  await supervisor.getByRole("link", { name: title }).click();
  await expect(supervisor.getByText("All day, 98450 00000")).toBeVisible();
  await expect(supervisor.getByRole("img", { name: "Photo 1 of the problem" })).toBeVisible();
  await inspect(supervisor, "maintenance-request-supervisor");
  await supervisor.getByRole("button", { name: "Add a step" }).click();
  await supervisor
    .getByLabel("What has to be checked or done")
    .fill("Close the valve of the flat above");
  await supervisor.getByRole("dialog").getByRole("button", { name: "Add step" }).click();
  // The one technician of the team got it by itself. The supervisor can still decide otherwise.
  await expect(supervisor.getByText("Given to Tarun Technician by itself")).toBeVisible();
  const give = supervisor.getByRole("button", { name: "Give to someone else" });
  await give.click();
  // Someone of the other team is not offered.
  const people = supervisor.getByLabel("Person");
  await expect(people.getByRole("option", { name: "Esha Supervisor" })).toHaveCount(0);
  await people.selectOption("Bala Supervisor");
  await inspect(supervisor, "maintenance-assign");
  await supervisor.getByRole("button", { name: "Give it to them" }).click();
  await expect(supervisor.getByText("Bala Supervisor got a message about it.")).toBeVisible();
  await give.click();
  await people.selectOption("Tarun Technician");
  await supervisor.getByRole("button", { name: "Give it to them" }).click();
  await expect(supervisor.getByText("Tarun Technician got a message about it.")).toBeVisible();
  await supervisor
    .getByLabel("Write something")
    .fill("The key of the flat above is at the office.");
  await supervisor.getByLabel("Only the team can read it").check();
  await supervisor.getByRole("button", { name: "Send" }).click();
  await expect(supervisor.getByText("wrote to the team")).toBeVisible();

  const context = await browser.newContext(phone);
  const technician = await context.newPage();
  await signIn(technician, "technician@example.com");
  await technician.getByRole("link", { name: "Maintenance work" }).click();
  await expect(technician.getByRole("heading", { name: /^To start/ })).toBeVisible();
  await inspect(technician, "phone-technician-work");
  await technician.getByRole("link", { name: title }).click();
  await expect(technician.getByText("The key of the flat above is at the office.")).toBeVisible();
  await expect(technician.getByRole("button", { name: "Give to someone else" })).toHaveCount(0);
  await technician.getByRole("button", { name: "Start work" }).click();
  await technician.getByRole("dialog").getByRole("button", { name: "Start work" }).click();
  await expect(technician.getByText("The work has started.")).toBeVisible();

  // What was typed without a connection is still there after the page was closed.
  await technician.getByRole("button", { name: "Finish work" }).click();
  const report = technician.getByRole("dialog").getByLabel("What you did");
  await expect(
    technician.getByText("1 step of the checklist still has to be checked."),
  ).toBeVisible();
  await context.setOffline(true);
  await report.fill("Closed the valve and sealed the joint.");
  await technician.getByRole("dialog").getByRole("button", { name: "Finish work" }).click();
  await expect(technician.getByText("Cannot reach CommunityOS.")).toBeVisible();
  await context.setOffline(false);
  await technician.reload();
  await technician.getByRole("button", { name: "Something is wrong for “Close the valve" }).click();
  await technician.getByLabel("What is wrong").fill("The valve is old and hard to turn.");
  await technician.getByRole("button", { name: "Record the problem" }).click();
  await expect(technician.getByText("The valve is old and hard to turn.")).toBeVisible();
  await technician.getByRole("button", { name: "Record time" }).click();
  await technician.getByLabel("Hours").fill("1");
  await technician.getByLabel("Minutes").fill("20");
  await technician.getByRole("dialog").getByRole("button", { name: "Record time" }).click();
  await expect(technician.getByText("1 h 20 min")).toBeVisible();
  await technician.getByRole("button", { name: "Record parts" }).click();
  await technician
    .getByLabel("Part", { exact: true })
    .selectOption({ label: "Tap washer, 84 pieces in the store" });
  await technician.getByLabel("How many pieces").fill("2");
  await technician.getByRole("dialog").getByRole("button", { name: "Record parts" }).click();
  await expect(technician.getByText("2 pieces")).toBeVisible();
  await inspect(technician, "phone-technician-request");
  await technician.getByRole("button", { name: "Finish work" }).click();
  await expect(report).toHaveValue("Closed the valve and sealed the joint.");
  await technician.getByRole("dialog").getByRole("button", { name: "Finish work" }).click();
  await expect(technician.getByText("The resident is asked whether it is solved.")).toBeVisible();

  // The resident reads the report, but neither the note to the team nor the parts.
  await resident.reload();
  await expect(resident.getByText("Closed the valve and sealed the joint.")).toBeVisible();
  await expect(resident.getByText("The key of the flat above")).toHaveCount(0);
  await expect(resident.getByText("Tap washer")).toHaveCount(0);
  await inspect(resident, "phone-maintenance-solved");
  await resident.getByRole("button", { name: "No, it is not" }).click();
  await resident.getByLabel("What is still wrong").fill("It drips again.");
  await resident.getByRole("button", { name: "Open again" }).click();
  await expect(resident.getByText("The request is open again")).toBeVisible();

  await technician.reload();
  await technician.getByRole("button", { name: "Start work" }).click();
  await technician.getByRole("dialog").getByRole("button", { name: "Start work" }).click();
  await technician.getByRole("button", { name: "Finish work" }).click();
  // The old report was sent, so nothing is left of it.
  await expect(report).toHaveValue("");
  await report.fill("Replaced the joint.");
  await technician.getByRole("dialog").getByRole("button", { name: "Finish work" }).click();
  await expect(technician.getByText("The resident is asked whether it is solved.")).toBeVisible();

  await resident.reload();
  await resident.getByRole("button", { name: "Yes, it is solved" }).click();
  await resident.getByLabel(/^How well was it done/).selectOption("4, well");
  await resident.getByRole("button", { name: "Close request" }).click();
  await expect(resident.getByText("The request is closed.")).toBeVisible();
  await expect(resident.getByText("4 of 5")).toBeVisible();
  await expect(resident.getByRole("button", { name: "Open again" })).toBeVisible();

  // A draft does not stay for the next person at this phone.
  await technician.goto(address);
  await technician.goto("/work");
  await technician.getByRole("link", { name: "No hot water" }).click();
  await technician.getByLabel("Write something").fill("I come at 4.");
  await technician.waitForFunction(() =>
    Object.keys(localStorage).some((k) => k.includes("draft")),
  );
  await technician.getByRole("button", { name: "Menu" }).click();
  await technician.getByRole("button", { name: "Sign out" }).click();
  await expect(technician.getByRole("heading", { name: "Sign in" })).toBeVisible();
  expect(await technician.evaluate(() => Object.keys(localStorage).join())).not.toContain("draft");
});

test("the maintenance manager looks after equipment, plans, contracts, parts and teams", async ({
  page,
}) => {
  await signIn(page, "maintenance@example.com");
  await page.getByRole("link", { name: "Maintenance", exact: true }).click();
  const tab = async (name: string, heading = name) => {
    await page.getByRole("navigation", { name: "Maintenance" }).getByRole("link", { name }).click();
    await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
  };
  const dialog = page.getByRole("dialog");
  await tab("Requests");
  await page.getByLabel("Which requests").selectOption("Closed and cancelled");
  await expect(page.getByRole("link", { name: "Bathroom drain is slow" })).toBeVisible();
  await inspect(page, "maintenance-requests");

  await tab("Teams");
  await expect(page.getByText("Tarun Technician")).toBeVisible();
  await inspect(page, "maintenance-teams");
  await page.getByRole("button", { name: "Close Plumbing" }).click();
  await dialog.getByRole("button", { name: "Close team" }).click();
  await expect(dialog.getByText("still go to this team")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Add a team" }).click();
  await dialog.getByLabel("Name").fill("Gardening");
  await dialog.getByRole("button", { name: "Add team" }).click();
  await expect(page.getByText("Gardening was added.")).toBeVisible();

  await tab("Settings", "Maintenance settings");
  await page.getByRole("button", { name: "Add a kind" }).click();
  await dialog.getByLabel("Name").fill("Garden");
  await dialog.getByLabel("Team").selectOption("Gardening");
  await dialog.getByRole("button", { name: "Add kind" }).click();
  await expect(page.getByRole("row", { name: /^Garden/ })).toContainText("Gardening");
  await page.getByRole("button", { name: "Add a detail to Garden" }).click();
  await dialog.getByLabel("Name").fill("Broken sprinkler");
  await dialog.getByRole("button", { name: "Add detail" }).click();
  await expect(page.getByRole("row", { name: /^Garden/ })).toContainText("Broken sprinkler");
  await inspect(page, "maintenance-settings");
  await page.getByRole("button", { name: "Change deadlines for urgent requests" }).click();
  await dialog.getByLabel("First reply within").fill("2");
  await inspect(page, "maintenance-deadlines");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("row", { name: /^Urgent/ })).toContainText("2 hours");
  await page.getByRole("button", { name: "Change working time" }).click();
  await dialog.getByLabel("Until").fill("08:00");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.getByText("Choose an end after the start.")).toBeVisible();
  await dialog.getByLabel("Until").fill("17:30");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("09:00 to 17:30")).toBeVisible();
  await page.getByRole("button", { name: "Add a holiday" }).click();
  await dialog.getByLabel("Day").fill("2027-01-26");
  await dialog.getByLabel("Name").fill("Republic Day");
  await dialog.getByRole("button", { name: "Add holiday" }).click();
  await expect(page.getByRole("button", { name: "Remove Republic Day" })).toBeVisible();
  await page.getByRole("button", { name: "Change what Tarun Technician knows" }).click();
  await dialog.getByRole("checkbox").first().check();
  await inspect(page, "maintenance-skills");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("The change counts for new requests.")).toBeVisible();
  await inspect(page, "maintenance-settings");
  await page.getByRole("button", { name: "Give out by hand" }).click();
  await expect(dialog.getByText("until a supervisor chooses who does them")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await tab("Equipment");
  await expect(page.getByRole("link", { name: "Generator" })).toBeVisible();
  await inspect(page, "equipment");
  await page.getByLabel("Search equipment").fill("basement");
  await expect(page.getByRole("link", { name: "Generator" })).toHaveCount(0);
  await page.getByRole("link", { name: "Water pump" }).click();
  await expect(page.getByText("Service the water pump")).toBeVisible();
  await page.getByRole("button", { name: "Add a reading" }).click();
  await dialog.getByLabel("Value").fill("4410.5");
  await dialog.getByRole("button", { name: "Add reading" }).click();
  await expect(page.getByText(/^4,?410\.5$/)).toBeVisible();
  await page.getByRole("button", { name: "Add a document" }).click();
  await dialog.getByLabel("File").setInputFiles({
    name: "pump manual.pdf",
    mimeType: "application/pdf",
    buffer: Buffer.from("%PDF-1.4\n%%EOF\n"),
  });
  await dialog.getByRole("button", { name: "Add document" }).click();
  await expect(page.getByRole("button", { name: "Download pump manual.pdf" })).toBeVisible();
  await page.getByRole("button", { name: "Report a problem" }).click();
  await expect(dialog.getByText("Water pump", { exact: true })).toBeVisible();
  await dialog.getByLabel("In a few words").fill("Pump is loud");
  await dialog.getByLabel("What is wrong").fill("Since the last service.");
  await dialog.getByRole("button", { name: "Send request" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Pump is loud" })).toBeVisible();
  await page.getByRole("link", { name: "Water pump" }).click();
  await expect(page.getByRole("link", { name: "Pump is loud" })).toBeVisible();
  await inspect(page, "equipment-details");

  await tab("Equipment");
  await page.getByRole("button", { name: "Add equipment" }).click();
  await dialog.getByLabel("Name").fill("Old pump");
  await dialog.getByLabel("Number", { exact: true }).fill("PMP-0");
  await dialog.getByLabel("Kind of request").selectOption("Water and drains");
  await inspect(page, "equipment-new");
  await dialog.getByRole("button", { name: "Add equipment" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Old pump" })).toBeVisible();
  await page.getByRole("button", { name: "Take out of use" }).click();
  await dialog.getByLabel("Reason").fill("Replaced by PMP-1.");
  await dialog.getByRole("button", { name: "Take out of use" }).click();
  await expect(page.getByText(/Out of use since .*Replaced by PMP-1\./)).toBeVisible();
  await expect(page.getByRole("button", { name: "Report a problem" })).toHaveCount(0);

  await tab("Regular work");
  await page.getByRole("button", { name: "Plan regular work" }).click();
  await dialog.getByLabel("What has to be done").fill("Inspect the lift");
  await dialog.getByLabel("Kind of request").selectOption("Lifts");
  await dialog.getByLabel("Equipment (optional)").fill("lift");
  await dialog.getByRole("list", { name: "Equipment found" }).getByRole("button").click();
  await dialog.getByLabel("First on").fill("2030-01-31");
  await dialog.getByLabel("Checklist (optional)").fill("Doors\nBrakes\n\nAlarm");
  await inspect(page, "maintenance-plan-new");
  await dialog.getByRole("button", { name: "Plan it" }).click();
  await expect(page.getByText("“Inspect the lift” is planned.")).toBeVisible();
  await expect(page.getByText(/3 steps/).first()).toBeVisible();
  await page.getByRole("button", { name: "Pause Inspect the lift" }).click();
  await dialog.getByRole("button", { name: "Pause" }).click();
  await expect(page.getByText("The regular work is paused.")).toBeVisible();
  await inspect(page, "maintenance-plans");

  await tab("Contracts");
  await page.getByRole("button", { name: "Add a contract" }).click();
  await dialog.getByLabel("Kind").selectOption("Warranty");
  await dialog.getByLabel("Company").fill("Cummins");
  await dialog.getByLabel("From").fill("2026-01-01");
  await dialog.getByLabel("Last day").fill("2025-01-01");
  await dialog.getByLabel("Add equipment that it covers").fill("GEN-1");
  await dialog.getByRole("list", { name: "Equipment found" }).getByRole("button").click();
  await expect(dialog.getByRole("list", { name: "Covers" })).toContainText("Generator");
  await dialog.getByRole("button", { name: "Add contract" }).click();
  await expect(dialog.getByText("Choose an end after the start.")).toBeVisible();
  await dialog.getByLabel("Last day").fill("2030-12-31");
  await dialog.getByRole("button", { name: "Add contract" }).click();
  await expect(page.getByText("The contract with Cummins was added.")).toBeVisible();
  await inspect(page, "maintenance-contracts");

  await tab("Spare parts");
  await page.getByRole("button", { name: "Correct Lift door roller" }).click();
  await dialog.getByLabel("Counted, in pieces").fill("3");
  await dialog.getByLabel("Why it was wrong").fill("One was broken.");
  await dialog.getByRole("button", { name: "Correct" }).click();
  await expect(page.getByRole("row", { name: /Lift door roller/ })).toContainText("Running low");
  await page.getByRole("button", { name: "History Lift door roller" }).click();
  await expect(dialog.getByText("Corrected after counting")).toBeVisible();
  await expect(dialog.getByText("-1 pieces")).toBeVisible();
  await inspect(page, "maintenance-part-history");
  await dialog.getByRole("button", { name: "Close" }).click();
  await expect(page.getByRole("row", { name: /Lift door roller/ })).toContainText("₹2,550.00");
  await inspect(page, "maintenance-parts");

  await page.getByRole("link", { name: "How messages reach you" }).click();
  const choice = page.getByRole("checkbox", { name: /^Maintenance/ });
  await expect(choice).toBeChecked();
  await choice.click();
  await expect(page.getByText("Saved.")).toBeVisible();
});
