import { requireOptionalNativeModule } from "expo";

export type LockState = {
  /** The society owns this phone and gave it to the app. */
  owner: boolean;
  locked: boolean;
  hasCode: boolean;
  /** After too many wrong codes. */
  waitSeconds: number;
};
export type Answer = "ok" | "wrong" | "wait";

type Phone = {
  /** Prints what the web screen shows. */
  print(title: string): Promise<void>;
  state(): LockState;
  setCode(code: string): Promise<void>;
  lock(): Promise<void>;
  /** Opens the settings of the phone. The next time the app is in front, it locks again. */
  leave(code: string): Promise<Answer>;
  /** Gives the phone back: it is an ordinary one again. */
  release(code: string): Promise<Answer>;
};

/** Only on Android. */
export const phone = requireOptionalNativeModule<Phone>("CommunityPhone");
