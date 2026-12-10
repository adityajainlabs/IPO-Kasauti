// Web stand-in for the phone lock before apply (app/lib/lock.dart, app/web/passkey.js):
// a passkey on this device (fingerprint, face, Windows Hello or device PIN).
// A check on this device only; nothing about it goes to our server.
// Like the app, 'nolock' blocks applying: set up a screen lock first.
export type LockResult = 'ok' | 'cancelled' | 'nolock';

const KEY = 'ipolagao.passkey.id';
const toB64 = (b: ArrayBuffer) => btoa(String.fromCharCode(...new Uint8Array(b)));
const fromB64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
// Byte 32 of authenticator data holds the flags; 0x04 = user verified (PIN/biometric).
const verified = (d: ArrayBuffer | null | undefined) => !!d && (new Uint8Array(d)[32] & 0x04) !== 0;

// Some embedded browsers never answer; give up after 90 s instead of waiting forever.
const limit = () => AbortSignal.timeout(90000);

async function create(): Promise<LockResult> {
  const cred = (await navigator.credentials.create({
    signal: limit(),
    publicKey: {
      rp: { name: 'IPOLagao' },
      user: { id: crypto.getRandomValues(new Uint8Array(16)), name: 'IPOLagao apply lock', displayName: 'IPOLagao' },
      challenge: crypto.getRandomValues(new Uint8Array(32)),
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }],
      authenticatorSelection: { userVerification: 'required', residentKey: 'discouraged' },
      timeout: 60000,
    },
  })) as PublicKeyCredential | null;
  if (!cred) return 'cancelled';
  const r = cred.response as AuthenticatorAttestationResponse;
  const data = r.getAuthenticatorData ? r.getAuthenticatorData() : null;
  if (data && !verified(data)) return 'cancelled';
  localStorage.setItem(KEY, toB64(cred.rawId));
  return 'ok';
}

export async function unlock(): Promise<LockResult> {
  if (!window.PublicKeyCredential || !navigator.credentials || !window.isSecureContext) return 'nolock';
  try {
    const id = localStorage.getItem(KEY);
    if (!id) return await create();
    const a = (await navigator.credentials.get({
      signal: limit(),
      publicKey: {
        challenge: crypto.getRandomValues(new Uint8Array(32)),
        allowCredentials: [{ type: 'public-key', id: fromB64(id) }],
        userVerification: 'required',
        timeout: 60000,
      },
    })) as PublicKeyCredential | null;
    return a && verified((a.response as AuthenticatorAssertionResponse).authenticatorData) ? 'ok' : 'cancelled';
  } catch (e) {
    const n = (e as Error)?.name;
    if (n === 'NotSupportedError' || n === 'SecurityError') return 'nolock';
    // shortcut: a deleted passkey also lands here (NotAllowedError); clearing site data makes a new one.
    return 'cancelled';
  }
}
