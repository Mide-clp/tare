/**
 * The glossary: every word Tare uses in its own sense, verbatim from docs/GUIDE.md (section 5, All terms), in its four
 * groups and in the designer's order. Each word has a stable key: help.ts points at it (`term`), and
 * `shell.terms = '<key>'` opens the All terms dialog at it from any page. Change a meaning in docs/GUIDE.md first.
 */
export const GROUPS = ['Cost words', 'Market words', 'Your record', 'Your account'] as const;
export type TermGroup = (typeof GROUPS)[number];
export type Term = { word: string; meaning: string; group: TermGroup };

export const GLOSSARY = {
  'cost': { group: 'Cost words', word: 'cost', meaning: 'How much worse your price was than the fair price, as a percent of the trade and in SOL.' },
  'fair-price': { group: 'Cost words', word: 'fair price', meaning: 'The price other people got in the same pool just before your trade, from CoinGecko.' },
  'your-size': { group: 'Cost words', word: 'your size moving the price', meaning: 'How far your own trade pushed the pool’s price. A bigger trade in a smaller pool moves it more.' },
  'timing': { group: 'Cost words', word: 'timing', meaning: 'How far the price moved between the fair price and the moment your trade landed.' },
  'fees-and-tips': { group: 'Cost words', word: 'fees and tips', meaning: 'The pool’s fee, Solana’s fee, any priority fee and any tip. Read exactly from your trade.' },
  'how-sure': { group: 'Cost words', word: 'how sure', meaning: 'Very sure: other trades landed within seconds of yours. Fairly sure: within a minute. Rough: from the minute’s average price.' },
  'left-out': { group: 'Cost words', word: 'left out', meaning: 'A trade Tare could not price. It is listed with the reason and is in no total.' },
  'trade': { group: 'Market words', word: 'trade', meaning: 'One swap of one token for another, in one transaction.' },
  'pool': { group: 'Market words', word: 'pool', meaning: 'One market where two tokens trade against each other.' },
  'exchange': { group: 'Market words', word: 'exchange', meaning: 'The program that ran your trade, such as Raydium, Orca or pump.fun.' },
  'slippage': { group: 'Market words', word: 'slippage', meaning: 'The worst price you agree to accept when you send a trade.' },
  'priority-fee': { group: 'Market words', word: 'priority fee', meaning: 'An extra fee you pay Solana to have a trade included sooner.' },
  'tip': { group: 'Market words', word: 'tip', meaning: 'A payment to a block builder for faster inclusion.' },
  'closed-trade': { group: 'Your record', word: 'closed trade', meaning: 'A buy you have since sold.' },
  'profit-and-loss': { group: 'Your record', word: 'profit and loss', meaning: 'What you made or lost, after costs.' },
  'simple-rule': { group: 'Your record', word: 'simple rule', meaning: '"Sell everything 2 hours after each buy." A yardstick for your own selling.' },
  'exit-plan': { group: 'Your record', word: 'exit plan', meaning: 'Your own list of steps for selling a token. Tare never acts on it.' },
  'limit': { group: 'Your record', word: 'limit', meaning: 'A number you set: largest size, share of a pool, daily loss or price impact.' },
  'practice-mode': { group: 'Your record', word: 'practice mode', meaning: 'Plan a trade estimates and never sends. On from the start.' },
  'address': { group: 'Your account', word: 'address', meaning: 'A wallet’s public name on Solana. Anyone can read what it did. It is not a key.' },
  'sign-in': { group: 'Your account', word: 'sign in', meaning: 'Proving a wallet is yours by signing a message in it. It is not a trade and costs nothing.' },
  'share-link': { group: 'Your account', word: 'share link', meaning: 'A read-only link to one wallet’s report. It expires, and you can take it back.' },
  'sample-wallet': { group: 'Your account', word: 'sample wallet', meaning: 'A made-up wallet with a month of trades, so you can try Tare without your own.' },
} as const satisfies Record<string, Term>;

export type TermKey = keyof typeof GLOSSARY;
export const TERM_KEYS = Object.keys(GLOSSARY) as TermKey[];
/** The words of one group, in order, with their keys. */
export const termsIn = (g: TermGroup) => TERM_KEYS.filter((k) => GLOSSARY[k].group === g).map((k) => ({ key: k, ...GLOSSARY[k] }));
/** The element id of a word's row in the All terms dialog. */
export const termAnchor = (k: TermKey) => `term-${k}`;
