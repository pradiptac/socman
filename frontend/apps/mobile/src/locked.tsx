import { useEffect, useState } from "react";
import { AppState, BackHandler } from "react-native";

import { phone, type Answer, type LockState } from "../modules/phone";

import { CodeInput, Page, Press, Problem } from "./look";
import { isGuardApp } from "./settings";
import { say } from "./words";

/** Null in the app for residents, and on any phone that the society did not give to this app. */
export function useLock() {
  const [state, setState] = useState<LockState | null>(
    () => (isGuardApp && phone?.state()) || null,
  );
  useEffect(() => {
    if (!isGuardApp || !phone) return;
    const lock = async () => {
      const now = phone!.state();
      if (now.owner && now.hasCode) await phone!.lock().catch(() => {});
      setState(phone!.state());
    };
    if (AppState.currentState === "active") void lock();
    // Whoever comes back from the settings of the phone is in the locked app again.
    const watch = AppState.addEventListener("change", (next) => next === "active" && void lock());
    return () => watch.remove();
  }, []);
  return { state: state?.owner ? state : null, look: () => setState(phone?.state() ?? null) };
}

export function ChooseCode({ onDone }: { onDone: () => void }) {
  const [code, setCode] = useState("");
  const [again, setAgain] = useState("");
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  const lock = async () => {
    if (code.length < 6) return setProblem(say.codeShort);
    if (code !== again) return setProblem(say.codeDiffers);
    setProblem(undefined);
    setBusy(true);
    try {
      await phone!.setCode(code);
      await phone!.lock();
      onDone();
    } catch {
      setProblem(say.failed);
      setBusy(false);
    }
  };
  return (
    <Page title={say.lockTitle} hint={say.lockHint}>
      <CodeInput label={say.code} value={code} onChange={setCode} />
      <CodeInput label={say.codeAgain} value={again} onChange={setAgain} />
      <Problem>{problem}</Problem>
      <Press words={say.lock} busy={busy} onPress={() => void lock()} />
    </Page>
  );
}

export function OpenPhone({ onClose }: { onClose: () => void }) {
  const [code, setCode] = useState("");
  const [problem, setProblem] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    const watch = BackHandler.addEventListener("hardwareBackPress", () => {
      onClose();
      return true;
    });
    return () => watch.remove();
  }, [onClose]);
  const ask = async (open: (code: string) => Promise<Answer>) => {
    setProblem(undefined);
    setBusy(true);
    const answer = await open(code).catch(() => null);
    setBusy(false);
    setCode("");
    if (answer === "ok") onClose();
    else setProblem(answer ? { wrong: say.wrongCode, wait: say.wait }[answer] : say.failed);
  };
  return (
    <Page title={say.leaveTitle} hint={say.leaveHint}>
      <CodeInput label={say.code} value={code} onChange={setCode} />
      <Problem>{problem}</Problem>
      <Press words={say.leave} busy={busy} onPress={() => void ask(phone!.leave)} />
      <Press words={say.back} quiet onPress={onClose} />
      <Problem>{say.releaseHint}</Problem>
      <Press words={say.release} quiet busy={busy} onPress={() => void ask(phone!.release)} />
    </Page>
  );
}
