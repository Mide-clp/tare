/**
 * The Solana wallets of the browser, with no wallet library. It uses the Wallet Standard, where wallets register
 * through window events. For older wallets, it uses injected window.solana style providers.
 * Tare only asks a wallet to connect and to sign one plain message. It never asks for a transaction, a key or a fee.
 *
 *   findWallets()          the wallets this browser has, by name (Wallet Standard first, then injected)
 *   w.connect()            the address the user picked in the wallet
 *   w.signMessage(text)    the signature bytes
 *   base58(bytes)          the signature as the API wants it
 */
export type BrowserWallet = {
  name: string;
  icon?: string;
  connect: () => Promise<string>;
  signMessage: (message: string) => Promise<Uint8Array>;
};

type StdAccount = { address: string; chains?: readonly string[] };
type StdWallet = {
  name: string; icon?: string; chains?: readonly string[]; accounts: readonly StdAccount[];
  features: Record<string, unknown>;
};
type Injected = {
  isPhantom?: boolean; isSolflare?: boolean; isBackpack?: boolean; publicKey?: { toString(): string } | null;
  connect: () => Promise<{ publicKey?: { toString(): string } } | void>;
  signMessage: (m: Uint8Array, enc?: string) => Promise<{ signature: Uint8Array } | Uint8Array>;
};

const registered: StdWallet[] = [];
let listening = false;

/** Joins the Wallet Standard handshake once. Loaded wallets answer app-ready; later wallets send register-wallet. */
function listen() {
  if (listening || typeof window === 'undefined') return;
  listening = true;
  const api = { register: (...ws: StdWallet[]) => { for (const w of ws) if (!registered.includes(w)) registered.push(w); return () => {}; } };
  window.addEventListener('wallet-standard:register-wallet', (e: Event) => {
    const cb = (e as CustomEvent).detail as ((a: typeof api) => void) | undefined;
    try { cb?.(api); } catch { /* ignore an error inside the wallet */ }
  });
  try {
    window.dispatchEvent(new CustomEvent('wallet-standard:app-ready', { detail: api }));
  } catch { /* old browsers do not support this */ }
}

const isSolana = (w: StdWallet) =>
  (w.chains ?? []).some((c) => c.startsWith('solana:')) && 'standard:connect' in w.features && 'solana:signMessage' in w.features;

function fromStandard(w: StdWallet): BrowserWallet {
  let account: StdAccount | null = null;
  return {
    name: w.name, icon: w.icon,
    async connect() {
      const f = w.features['standard:connect'] as { connect: (i?: { silent?: boolean }) => Promise<{ accounts: readonly StdAccount[] }> };
      const r = await f.connect();
      account = (r.accounts ?? w.accounts).find((a) => (a.chains ?? ['solana:mainnet']).some((c) => c.startsWith('solana:'))) ?? r.accounts[0] ?? null;
      if (!account) throw new Error('the wallet shared no Solana address');
      return account.address;
    },
    async signMessage(text: string) {
      if (!account) throw new Error('connect the wallet first');
      const f = w.features['solana:signMessage'] as { signMessage: (...i: { account: StdAccount; message: Uint8Array }[]) => Promise<{ signature: Uint8Array }[]> };
      const [out] = await f.signMessage({ account, message: new TextEncoder().encode(text) });
      return out.signature;
    },
  };
}

function fromInjected(name: string, p: Injected): BrowserWallet {
  return {
    name,
    async connect() {
      const r = await p.connect();
      const key = (r && 'publicKey' in r ? r.publicKey : null) ?? p.publicKey;
      if (!key) throw new Error('the wallet shared no address');
      return key.toString();
    },
    async signMessage(text: string) {
      const r = await p.signMessage(new TextEncoder().encode(text), 'utf8');
      return r instanceof Uint8Array ? r : r.signature;
    },
  };
}

/** Waits a moment for wallets to register, then lists them (deduplicated by name). */
export async function findWallets(waitMs = 120): Promise<BrowserWallet[]> {
  listen();
  await new Promise((r) => setTimeout(r, waitMs));
  const out: BrowserWallet[] = registered.filter(isSolana).map(fromStandard);
  const w = window as unknown as { phantom?: { solana?: Injected }; solflare?: Injected; backpack?: Injected; solana?: Injected };
  const injected: [string, Injected | undefined][] = [
    ['Phantom', w.phantom?.solana], ['Solflare', w.solflare], ['Backpack', w.backpack],
    ['Solana wallet', w.solana && !w.solana.isPhantom ? w.solana : undefined],
  ];
  for (const [name, p] of injected) if (p && !out.some((x) => x.name.toLowerCase() === name.toLowerCase())) out.push(fromInjected(name, p));
  return out;
}

const ALPHABET = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
/** Base58 (Bitcoin alphabet), as Solana writes signatures and addresses. */
export function base58(bytes: Uint8Array): string {
  let zeros = 0;
  while (zeros < bytes.length && bytes[zeros] === 0) zeros++;
  const digits: number[] = [];
  for (let k = zeros; k < bytes.length; k++) {
    let carry = bytes[k];
    for (let i = 0; i < digits.length; i++) { carry += digits[i] * 256; digits[i] = carry % 58; carry = Math.floor(carry / 58); }
    while (carry) { digits.push(carry % 58); carry = Math.floor(carry / 58); }
  }
  return '1'.repeat(zeros) + digits.reverse().map((d) => ALPHABET[d]).join('');
}
