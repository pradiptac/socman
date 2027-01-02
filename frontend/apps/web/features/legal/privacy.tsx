import type { ReactNode } from "react";

/**
 * DRAFT. A lawyer confirms the text before it is published, see docs/security/privacy.md. Then enter the day here, which
 * takes the warning away. It stays in English until then, so that nothing unconfirmed is translated.
 */
export const confirmedOn: string | null = null;

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3">
      <h2>{title}</h2>
      {children}
    </section>
  );
}

const List = ({ children }: { children: ReactNode }) => (
  <ul className="list-disc space-y-2 pl-5">{children}</ul>
);

export function Privacy({ contact }: { contact?: string }) {
  return (
    <article lang="en" className="space-y-8">
      <div className="space-y-4">
        <h1>Privacy</h1>
        {confirmedOn === null ? (
          <p role="note" className="rounded-md border border-warning bg-warning-soft p-4">
            <strong>This is a draft.</strong> No lawyer has confirmed it yet, and it does not hold
            until then.
          </p>
        ) : (
          <p className="text-muted-foreground">It holds since {confirmedOn}.</p>
        )}
        <p>
          CommunityOS helps housing societies and clubs with their daily work: visitors at the gate,
          bills, repairs, notices. This page is for everyone who uses it on the web or in the apps.
        </p>
      </div>
      <Part title="Who decides about your data">
        <p>
          Your society decides which data it keeps about you and why. We store it for the society
          and follow its instructions. Your first contact is therefore the office of your society.
        </p>
      </Part>
      <Part title="What we keep, and why">
        <List>
          <li>
            <strong>Your account:</strong> name, email address, phone number if you add it, and a
            coded form of your password. For signing in and for messages.
          </li>
          <li>
            <strong>Your sign-ins:</strong> the time, the kind of device and its network address. So
            that you and we notice when somebody else uses your account.
          </li>
          <li>
            <strong>Your home:</strong> who owns it and who lives in it, vehicles, pets, household
            help, emergency contacts if you enter them.
          </li>
          <li>
            <strong>The gate:</strong> visitors with name, purpose, vehicle and times, parcels, and
            what leaves the society. Of a group or of workers, the names. Phone numbers of visitors
            are stored encrypted.
          </li>
          <li>
            <strong>Renovation work in your home:</strong> what is done, when and by which company.
          </li>
          <li>
            <strong>Money:</strong> bills, payments and receipts of your home. We do not keep card
            numbers, and nobody pays inside the apps.
          </li>
          <li>
            <strong>What you write:</strong> requests with photos, adverts, small shops and orders,
            messages about adverts, answers in polls, group notices, ratings.
          </li>
          <li>
            <strong>Alarms:</strong> who raised one, where and when, if you use the alarm button.
          </li>
          <li>
            <strong>Children who leave alone:</strong> only if a parent turns it on: the first name,
            the home and the time.
          </li>
          <li>
            <strong>Staff of the society:</strong> contract, attendance, leave and pay.
          </li>
          <li>
            <strong>What happens in the app:</strong> who changed what and when, as proof.
          </li>
          <li>
            <strong>What did not work:</strong> how often something failed in a society, for 90
            days. It does not say for whom.
          </li>
        </List>
        <p>
          We do not collect where you are, your contacts, Aadhaar or PAN numbers of residents, your
          face or fingerprints. There are no advertisers and no tracking, and we sell no data.
        </p>
      </Part>
      <Part title="What the apps may use on your phone">
        <List>
          <li>
            <strong>Camera and photos:</strong> only when you add a photo or scan a code.
          </li>
          <li>
            <strong>Messages:</strong> if you allow them. You can turn them off at any time.
          </li>
        </List>
      </Part>
      <Part title="Who sees it">
        <List>
          <li>
            <strong>The office of your society,</strong> for its work. Each person there sees only
            what their task needs.
          </li>
          <li>
            <strong>Guards,</strong> what they need at the gate.
          </li>
          <li>
            <strong>Your neighbours,</strong> your name and home only if you agreed to it, and what
            you publish yourself.
          </li>
          <li>
            <strong>Messages about an advert,</strong> only the two of you. If one of you reports
            the conversation, the office can read it up to that moment.
          </li>
          <li>
            <strong>An order from a small shop,</strong> only the shop and the buyer.
          </li>
          <li>
            <strong>What you note about the pay of your household help,</strong> only the people of
            your home.
          </li>
          <li>
            <strong>A problem that you report,</strong> the office. If it passes the report on, we
            see what you wrote, but not your name.
          </li>
          <li>
            <strong>Our own staff,</strong> only if the society allows it for a limited time. The
            society sees what they opened.
          </li>
        </List>
      </Part>
      <Part title="Who works for us">
        <List>
          <li>A hosting company in India stores everything.</li>
          <li>An email company gets your address, the title of the message and a link.</li>
          <li>
            Google and Apple bring messages to the apps. They can read the title, the name of your
            society and which screen it opens.
          </li>
          <li>Browser makers bring messages to browsers. The title is encrypted for them.</li>
          <li>
            If you agreed to SMS or WhatsApp, the company that sends them gets your number and the
            text.
          </li>
        </List>
      </Part>
      <Part title="How long we keep it">
        <p>
          Visitors stay for one year, unless your society chose another period. Requests stay for
          three years, and bills and payments for eight. For the rest the periods are not decided
          yet.
        </p>
      </Part>
      <Part title="What you can do">
        <List>
          <li>
            See your data: most of it is in the app, and under “Your sign-in” you can download a
            copy. Ask the office for the rest.
          </li>
          <li>Correct it: in the app, or ask the office.</li>
          <li>Take back an agreement, for example to be in the list of neighbours: in the app.</li>
          <li>
            Delete your account: in the app under “Your sign-in”, or{" "}
            <a href="/delete-account" className="link">
              on this page
            </a>
            , which also says what stays.
          </li>
          <li>Complain: to the office, to us, or to the data protection authority.</li>
        </List>
      </Part>
      <Part title="Children">
        <p>
          The apps are for adults. A household can enter a child without a login. Accounts for
          children are not offered.
        </p>
      </Part>
      <Part title="How to reach us">
        <p>
          {contact ? (
            <>
              Write to{" "}
              <a href={`mailto:${contact}`} className="link">
                {contact}
              </a>
              .
            </>
          ) : (
            "Ask the office of your society. It passes on what we have to answer."
          )}
        </p>
      </Part>
    </article>
  );
}
