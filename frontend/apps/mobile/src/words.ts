import { getLocales } from "expo-localization";

import { choose, type Words } from "./languages";

// The web screens speak the language that the person chose. What the app says by itself comes before that, so it
// follows the phone.
export const say: Words = choose(getLocales().map((one) => one.languageCode));
