import { t } from "@/lib/language";

import type { Help } from "./help";

/** For residents, guards and technicians, in all languages. */
export const everydayHelp: Help = {
  "/calendar": () => [
    t("You see one month: meetings, your bookings, your bills, and the last days to vote."),
    t("Press a line to open what it is about."),
    t("“Into my calendar” puts one entry into the calendar of your phone."),
    t("It is a copy. If the time changes here, add it again."),
  ],
  "/letters": () => [
    t("Ask for a letter about your home, such as that nothing is unpaid or that you live here."),
    t("The office reads it and issues it. You get a message, and can print it or save it as PDF."),
    t("A letter that nothing is unpaid is only issued when that is true."),
    t("Whoever gets the letter can scan its code and see whether it is genuine."),
  ],
  "/works": () => [
    t("You want to renovate? Enter what is done, on which days, and the names of the workers."),
    t("The office allows it or says why not. You get a message."),
    t(
      "The guard then finds the workers in a list, and lets them in on these days at the hours of the society.",
    ),
    t("Somebody else comes? Change the names here. The guard sees it at once."),
  ],
  "/visitors": () => [
    t("Invite a visitor: say who comes and when. You get a code and a picture to send to them."),
    t("The guard scans the code and lets them in. You need not do anything more."),
    t(
      "When somebody comes without a code, the guard asks you on your phone. Let them in or turn them down.",
    ),
    t("If nobody in your home answers within five minutes, the guard decides and writes why."),
    t("You can cancel an invitation at any time. Its code then opens nothing."),
  ],
  "/gate": () => [
    t(
      "Choose your gate and start the shift. End it when you go, so that nobody works in your name.",
    ),
    t("Scan or type the code of a visitor. Green means let in. Red says why not."),
    t("No code? Find the home, enter who it is, and ask. The home answers on its phone."),
    t("Police, fire brigade and ambulance: let them in at once, and enter it afterwards."),
    t("Record when somebody leaves. Otherwise they count as still inside."),
  ],
  "/patrol": () => [
    t("Start the round, and go to the points in any order."),
    t("Scan the printed code at each point with your phone."),
    t("End the round. If you left a point out, write why. Your supervisor reads it."),
  ],
  "/safety": () => [
    t("In an emergency, call for help first. The numbers are at the top of this screen."),
    t("Then raise an alarm. The guards hear it at once, and you see who comes."),
    t("This application does not call the police, the fire brigade or an ambulance for you."),
  ],
  "/parcels": () => [
    t("Guards enter a parcel when it arrives, and the home gets a message."),
    t("Fetch it at the gate. The guard writes down who took it."),
    t("Somebody else fetches it for you? Make a code and give it to them."),
  ],
  "/helpers": () => [
    t(
      "Register who works in your home, such as a cook or a cleaner. They get a code for the gate.",
    ),
    t("You see here when they come and go."),
    t("Under “Days and pay” you can note the wage and what you paid. Only your home sees it."),
    t("End it when they stop working for you. They then no longer come in for your home."),
  ],
  "/my-bills": () => [
    t("Here are your bills, what is paid, and what is still open."),
    t(
      "Pay as the bill says, for example by scanning its UPI code. No money moves through this application.",
    ),
    t("After paying, open the bill and choose “I have paid this” with the number of the transfer."),
    t("The office compares it with the bank. Then it counts, and you get a receipt."),
  ],
  "/maintenance": () => [
    t("Write what is broken and where. A photo helps."),
    t(
      "You see who works on it and by when it should be done. You get a message when that changes.",
    ),
    t("When it is done, say how it was. Not done well? Open it again."),
  ],
  "/work": () => [
    t("This is what has to be done. Red ones are late, so begin with them."),
    t("Open one, start the work, and write what you did. Add photos and the parts you used."),
    t("It works without internet too. What you enter goes out when the connection is back."),
  ],
  "/my-work": () => [
    t("Check in when you begin and check out when you go."),
    t("Your shifts are here, and what you were paid."),
    t("Ask for leave here. You get a message when it is decided."),
  ],
  "/places": () => [
    t(
      "Choose a place, a day and a time. You see the price and until when you can cancel for free.",
    ),
    t("Some places need an answer of the office. The time is kept for you until then."),
    t("The price comes with the next bill of your home."),
    t("Is the time taken? Choose “Wait for it”, and you get a message if it becomes free."),
  ],
  "/requests": () => [
    t("Ask here when somebody moves in or out, or when something about your home is wrong."),
    t("The office checks it and decides. Nothing changes before that."),
    t("You get a message with the answer. You can take a request back until then."),
  ],
};
