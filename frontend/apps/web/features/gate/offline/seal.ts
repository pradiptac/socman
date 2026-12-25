/** The cryptography of a gate device. The matching half is backend/internal/platform/secure/sign.go. */

const curve = { name: "ECDSA", namedCurve: "P-256" };
const signing = { name: "ECDSA", hash: "SHA-256" };

export type Signed = { payload: string; signature: string };
export type Sealed = { iv: Uint8Array<ArrayBuffer>; data: ArrayBuffer };

const toBase64 = (bytes: ArrayBuffer) =>
  btoa(Array.from(new Uint8Array(bytes), (byte) => String.fromCharCode(byte)).join(""));
const fromBase64 = (text: string) => Uint8Array.from(atob(text), (char) => char.charCodeAt(0));
const encode = (text: string) => new TextEncoder().encode(text);

/** A pair whose private half cannot be read, not even by this page. */
export async function newDeviceKey() {
  const pair = await crypto.subtle.generateKey(curve, false, ["sign", "verify"]);
  return { pair, publicKey: toBase64(await crypto.subtle.exportKey("raw", pair.publicKey)) };
}

export const readServerKey = (key: string) =>
  crypto.subtle.importKey("raw", fromBase64(key), curve, false, ["verify"]);

export async function sign(key: CryptoKey, content: unknown): Promise<Signed> {
  const payload = JSON.stringify(content);
  return { payload, signature: toBase64(await crypto.subtle.sign(signing, key, encode(payload))) };
}

/** Returns what the server signed, and throws when it was not the server. */
export async function open<T>(key: CryptoKey, { payload, signature }: Signed): Promise<T> {
  const genuine = await crypto.subtle.verify(signing, key, fromBase64(signature), encode(payload));
  if (!genuine) throw new Error("The signature is wrong.");
  return JSON.parse(payload) as T;
}

export const newStoreKey = () =>
  crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);

export async function seal(key: CryptoKey, content: unknown): Promise<Sealed> {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt(
    { name: "AES-GCM", iv },
    key,
    encode(JSON.stringify(content)),
  );
  return { iv, data };
}

export async function unseal<T>(key: CryptoKey, { iv, data }: Sealed): Promise<T> {
  const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv }, key, data);
  return JSON.parse(new TextDecoder().decode(plain)) as T;
}

/** As the bundle writes it: SHA-256 in base64. */
export const hashToken = async (token: string) =>
  toBase64(await crypto.subtle.digest("SHA-256", encode(token)));
