# Apps for phones

Why it is built like this: [ADR-0059](../decisions/ADR-0059-apps.md), locked phones: [ADR-0060](../decisions/ADR-0060-locked-gate-phones.md).

**State on 2026-12-27.** Both Android apps were built and tried on a simulated phone with Android 15.

- Seen to work: signing in to both apps, starting a shift, the camera of the gate, the back button, no connection, locking a phone, a wrong and the right code, the home button and a
  restart while locked, and giving the phone back.
- **Not tried:** a real phone, a message through Google or Apple, printing, sharing and photos in the app, and handing an entry to the calendar of the phone, and opening the phone's settings with the code, because the simulated phone has none.
- **The iPhone app was never compiled.** Only its project was generated.

## What the owner does

| | Why | Cost |
|---|---|---|
| 1. Check that the name "CommunityOS" is free, as a trade mark and in both stores | Changing it later loses the people who know it | A lawyer for trade marks |
| 2. Agree to the IDs `app.communityos.resident` and `app.communityos.gate`, or name others | **They can never change** after the first upload | |
| 3. Get a D-U-N-S number for the company | Both stores ask companies for it. It can take 30 days | Free |
| 4. Open a **company** account at Google Play | A personal one first needs a test with 12 people over 14 days | 25 US dollars once |
| 5. Open a company account at Apple | Needs a website and an email address of the company | 99 US dollars a year |
| 6. Open a Firebase project at Google | It brings the messages to Android | Free |
| 7. Keep the signing key and its password in two safe places | Without it no new version can be made for phones that got the app directly | |

Fees and rules as read on 2026-12-27.

## What the stores ask for

| They ask | We have |
|---|---|
| **An account can be deleted in the app**, and Google also wants a web page for it | "Your sign-in", "Delete your account". The web page is `/delete-account`; enter it in the Play Console. It says what stays (ADR-0061) |
| Where people write to each other: rules, reporting, **blocking a person**, and a filter | House rules before the first text, a word list, reporting and blocking (ADR-0062). The office decides about reports; the stores expect that within a day |
| **Privacy policy**, on a web page and in the app | A draft at `/privacy`, also in the app. **A lawyer has to confirm it.** Then enter the day in `features/legal/privacy.tsx`, which takes the warning away |
| A login for those who check the app | An invented society on a test installation. Never a real one |
| What data the app collects | Take it from [personal data](../security/privacy.md). No advertising, no measuring, no place |
| More than a website in a frame (Apple) | Messages, camera, printing, links. Apple decides |
| An address for questions (Apple) | **Missing.** Choose one and set `CONTACT_EMAIL` on web |

**Do not upload before the lawyer has confirmed the privacy policy and there is an address.** A test with invited people ("internal testing" at Google) and installing the file directly are possible before.

## For the trial

The [trial](../runbooks/trial.md) has apps with IDs of their own, `APP_ID=app.communityos.trial` and `GUARD_APP_ID=app.communityos.trial.gate`, and a key of its own. So the IDs above
stay free until the owner has agreed to them, and nobody has to remove the trial before installing the real app.

## Build for Android

On a machine with Node 24, Java 17 or newer and the Android SDK. Not on GitHub: it takes long.

```
make setup
make app APP=resident      # or APP=guard
```

| Setting | |
|---|---|
| `WEB_ADDRESS` | The https address of the installation. The app opens this one and no other |
| `BUILD_NUMBER` | A whole number, higher than the last one |
| `SIGNING_STORE`, `SIGNING_ALIAS`, `SIGNING_PASSWORD` | The signing key. Make it once: `keytool -genkeypair -v -keystore gate.jks -alias gate -keyalg RSA -keysize 4096 -validity 10000` |
| `GOOGLE_SERVICES_FILE` | From Firebase, with both apps in it. Without it the app brings no messages |
| `APP_ID`, `GUARD_APP_ID` | Only if they differ from the table above |
| `ANDROID_HOME` | Where the Android SDK is |

The result is in `frontend/apps/mobile/dist`: `.aab` for the store, `.apk` for a phone. **Keys and the Firebase file never go into the repository.**

To try the app with your own machine: `adb reverse tcp:3000 tcp:3000`, and build without `RELEASE`. The default address is `http://localhost:3000`.

## iPhone

`pnpm exec expo prebuild --platform ios` makes the Xcode project with the same settings. It is then built, signed and uploaded with Xcode on a Mac. The first time, check
everything: nobody has compiled it. There is no app for the gate on iPhone, and no printing.

## Connect the server

| Setting of api and worker | |
|---|---|
| `FCM_KEY` | Key of a service account in Firebase that may only send messages, `base64 -w0 key.json` |
| `APNS_KEY`, `APNS_KEY_ID`, `APNS_TEAM_ID` | Key for messages from Apple, `base64 -w0 AuthKey_….p8` |
| `APNS_APP_ID` | The ID of the app for residents |

| Setting of web, so that links in emails open the app | |
|---|---|
| `ANDROID_APPS` | `app.communityos.resident=<SHA-256>`. From "App signing" in the Play Console, **not** from your own key; for files installed directly, the one that `make app` shows |
| `IOS_APPS` | `<team>.app.communityos.resident` |
| `CONTACT_EMAIL` | Whom people write to about their data. Stands on `/privacy` and `/delete-account` |

Then turn messages on in the app, ask for a visitor at the gate, and look whether the phone rings while it is locked.

## Lock a phone of the gate

1. **Empty the phone** (factory reset). At the start, add no account and no Wi-Fi password that others use.
2. Turn on developer options and USB debugging. Connect it to a computer.
3. `adb install guard-<number>.apk`
4. `adb shell dpm set-device-owner app.communityos.gate/app.communityos.phone.Owner`. It must answer "Success". "Already some accounts" means that the phone was not empty.
5. Turn USB debugging off. Open the app. **The supervisor chooses the code** and keeps it.
6. Turn the phone off and on. It has to open the app by itself.

| | |
|---|---|
| Change the Wi-Fi | "Open the phone" at the top, code. Come back to the app, and it is locked |
| Give the phone back, or change the code | "Open the phone", then "Stop locking this phone". Do steps 1 to 5 again for a new code |
| A new version | From the store, or with "Open the phone" and `adb install -r`. The lock stays |
| The code is lost | Empty the phone with its buttons, and begin again |
| The phone is lost | The supervisor removes it under Devices, and ends the sign-in of whoever used it |
