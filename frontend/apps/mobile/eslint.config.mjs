import expo from "eslint-config-expo/flat.js";

export default [...expo, { ignores: [".expo", "android", "ios"] }];
