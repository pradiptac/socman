import { t } from "@/lib/language";

import type { Help } from "./help";

/** For the office, in English and Hindi. */
export const officeHelp: Help = {
  "/bring-in": () => [
    t("Get the empty table, fill it in with Excel, and choose the file here."),
    t(
      "Every row is checked first. A mistake is shown with its row, and nothing is saved until you say so.",
    ),
    t("Begin with the units, then the people, then the vehicles. The rest needs them."),
    t("Choose a file only once. For a big society use several files."),
  ],
  "/letters/wording": () => [
    t("Begin with one of our texts, and change it to what your society really wants to say."),
    t("Let somebody who knows the rules read it, and confirm it. Only then can people ask for it."),
    t("Changing the words later takes the confirmation away. Issued letters stay as they are."),
  ],
  "/meetings": () => [
    t("Plan the meeting with its agenda. Everybody who may come sees it."),
    t(
      "For a general meeting, put the papers together: accounts, budget and resolutions. Check them.",
    ),
    t("Then give them to the owners. From then on they no longer change."),
    t("You can add a link to a video meeting. Who came by video you note like the others."),
    t("On the day, note who came for each home. Whether that is enough, your bylaws say."),
  ],
  "/tasks": () => [
    t(
      "Write what has to be done, who does it and by when. They get a message, and a reminder the day before.",
    ),
    t("You can also add a task from a meeting or a resolution. Then it says where it was decided."),
    t("What is late stands at the top. Whoever gave the task hears of it too."),
    t("Only the office and the committee see tasks. Whoever does one says here when it is done."),
  ],
  "/handovers": () => [
    t("Start it when somebody in the committee or the office passes their work on."),
    t("The one who leaves reads what is open, adds what the next one should know, and hands over."),
    t("The one who comes reads it and confirms. Both keep the same list."),
    t("No right ends by this. Take away what is no longer needed under People."),
  ],
  "/units": () => [
    t("Every home and shop, with who owned it and who lived there on any day."),
    t("A flat is sold? End the old ownership with its date, and enter the new one with its proof."),
    t("Never write a new name over an old one. Old bills and visits need the person of that time."),
  ],
  "/residents": () => [
    t("Everybody who owns a home or lives in one. Add the person first, then their home."),
    t("Somebody moves out? End the stay with its date. The person stays in the register."),
    t("Invite those who want to use the application. They need an email address."),
  ],
  "/people": () => [
    t("These are the people who can sign in, and what each of them may do."),
    t("Give each the smallest role that is enough. At least two should be administrators."),
    t("Somebody leaves? Remove them. They are out at once."),
  ],
  "/gates": () => [
    t("Add each gate. A desk at the door of a building is a gate too."),
    t("Prepare the phone or tablet of the gate here. Is one lost? Remove it at once."),
    t(
      "You can print a code for visitors, who then ask the home themselves. The guard still decides.",
    ),
  ],
  "/dues": () => [
    t("What each home has not paid, and since when."),
    t("Open a home to see its bills and payments."),
    t("Shops and others who own no home are counted apart, below the homes."),
  ],
  "/billing": () => [
    t("First enter the charges: what each home pays, and from when."),
    t("Prepare the bills of a month. Look at the sum and at a few homes, then submit them."),
    t("A second person approves them. Only then do they go out and count."),
    t("Did you see a mistake before that? Discard them, correct it, and prepare them again."),
  ],
  "/meters": () => [
    t("Enter what each meter shows, or bring the readings in from Excel."),
    t("The next bill charges what was used between the last two readings."),
    t("A wrong reading? Remove it and enter the right one, as long as no bill used it."),
  ],
  "/payments": () => [
    t("Enter each payment with the day on which it arrived. It pays the oldest bill first."),
    t(
      "Many at once? Use “Bring in lists”, or read the statement of the bank under “Bank and cash”.",
    ),
    t("What is paid too much waits and pays the next bill by itself."),
    t("A payment is never deleted. Undo it with a reason, and a second person approves."),
  ],
  "/payers": () => [
    t("For everybody who pays the society but owns no home, such as a shop or a mobile tower."),
    t("Add what they pay each month, then prepare the bills. A second person approves them."),
    t("With a link they can see and print their own bills. You can stop it at any time."),
    t(
      "A bill is too high? Open it and choose “Take something off”. A second person approves that too.",
    ),
  ],
  "/expenses": () => [
    t("Enter what the society paid, with the receipt and the right account."),
    t("Above a limit it counts only once a second person has approved it."),
    t("The limit is in the settings of the accounts."),
  ],
  "/bank": () => [
    t("Choose an account and bring in the statement of the bank, as Excel or CSV."),
    t("For each line you see what it could be. Confirm it, record it, or set it aside."),
    t("Then compare the balance. What is left over is a mistake or still on its way."),
  ],
  "/entries": () => [
    t("Everything that touches money becomes an entry here by itself."),
    t("Write one by hand only for what no other screen does, such as tax that the bank kept back."),
    t("What is posted is never changed. Undo it, and write the right one."),
  ],
  "/corrections": () => [
    t("Here is what somebody asked to undo or lower, and what became of it."),
    t(
      "Nothing is deleted. A correction adds an entry beside the old one, so that both can be seen.",
    ),
    t("Nobody approves what they asked for themselves."),
  ],
  "/statements": () => [
    t("What the society has, owes, earned and spent. It follows from the entries."),
    t("Close a month once the bank was compared. After that nothing in it changes."),
    t("A mistake in a closed month is corrected in the month that is open."),
  ],
  "/approvals": () => [
    t("What others asked for and you may decide. Open each and look before you approve."),
    t("What you asked for yourself is not here. Somebody else has to decide it."),
    t("If you turn something down, write why. The person reads it."),
  ],
  "/notices": () => [
    t("Write to everybody, or only to owners, tenants, some buildings or units."),
    t("Before you send it, you see how many people it reaches."),
    t("Afterwards you see who read it."),
  ],
  "/problems": () => [
    t("Somebody found a problem with this application. Try it yourself with “Open the screen”."),
    t("Often an explanation is enough. Write it as the answer, and the person gets a message."),
    t("Does something not work? Pass it on. Nobody learns who wrote it."),
  ],
};
