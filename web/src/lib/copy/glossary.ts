/**
 * The glossary: every word Tare uses in its own sense, in four groups, verbatim from the designer's copy file
 * (docs/design/prototype/js/copy.js, `words`; the same as docs/GUIDE.md, All terms). Change a meaning there first, then
 * here. A word's key is its slug ("fees and tips" is fees-and-tips): help sentences name the word (help.ts), and
 * `#/guide?term=<word or slug>` or `shell.terms = '<word or slug>'` opens All terms at it from any page.
 */
export const WORDS = {
  'Cost words': [
    ['cost', 'How much worse your price was than the fair price, as a percent of the trade and in SOL.'],
    ['fair price', 'The price other people got in the same pool just before your trade, from CoinGecko.'],
    ['your trade size moved the price', 'The part of the cost caused by your own trade pushing the pool’s price. A bigger trade in a smaller pool moves it more.'],
    ['the price moved before your trade landed', 'The part of the cost from the market moving between when you sent the trade and when it landed.'],
    ['size or waiting, can\'t tell which', 'Cost on trades where too few other trades were nearby to say whether your size or the wait moved the price.'],
    ['fees and tips', 'Solana’s fee, any priority fee and any tip. The pool’s own fee is part of the price you got.'],
    ['how sure', 'Very sure: other trades landed within seconds of yours. Fairly sure: within a minute. Rough: from the minute’s average price.'],
    ['could not be priced', 'A trade with no fair price to compare against. It is listed with the reason and is in no total.']
  ],
  'Market words': [
    ['trade', 'One swap of one token for another, in one transaction.'], ['pool', 'One market where two tokens trade against each other.'],
    ['exchange', 'The program that ran your trade, such as Raydium, Orca or pump.fun.'], ['app', 'The site or wallet you sent the trade from, such as Jupiter.'], ['slippage', 'The worst price you agree to accept when you send a trade.'],
    ['priority fee', 'An extra fee you pay Solana to have a trade included sooner.'], ['tip', 'A payment to a block builder for faster inclusion.']
  ],
  'Your record': [
    ['closed trade', 'A buy you have since sold.'], ['profit and loss', 'What you made or lost, after costs.'],
    ['simple rule', '"Sell everything 2 hours after each buy." A yardstick for your own selling.'], ['exit plan', 'Your own list of steps for selling a token. Tare never acts on it.'],
    ['limit', 'A number you set: largest size, share of a pool, daily loss or price impact.'], ['practice mode', 'Plan a trade builds and checks each order but does not open your wallet. On from the start.'], ['place a trade', 'Open a checked order in your own wallet, which asks you to approve it. One trade at a time. Coming soon.'], ['trial run', 'A test of an order on Solana that changes nothing, run before your wallet opens.']
  ],
  'Your account': [
    ['address', 'A wallet’s public name on Solana. Anyone can read what it did. It is not a key.'],
    ['sign in', 'Proving a wallet is yours by signing a message in it. It is not a trade and costs nothing.'],
    ['share link', 'A read-only link to one wallet’s report. It expires, and you can take it back.'],
    ['sample wallet', 'A sample wallet with a month of real trades, so you can try Tare without your own.']
  ]
} as const satisfies Record<string, readonly (readonly [string, string])[]>;

export type TermGroup = keyof typeof WORDS;
export const GROUPS = Object.keys(WORDS) as TermGroup[];
export type Term = { key: string; word: string; meaning: string; group: TermGroup };

/** A word's key: lower case, runs of anything else to one hyphen (the platform's slugOf, so its links match). */
export const termKey = (w: string) => w.toLowerCase().replace(/'/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
export const TERMS: Term[] = GROUPS.flatMap((group) => WORDS[group].map(([word, meaning]) => ({ key: termKey(word), word, meaning, group })));
const BY_KEY = new Map(TERMS.map((t) => [t.key, t]));
/** Old words that still reach their term (links and marks made before the term list renamed them). */
const OLD: Record<string, string> = { timing: 'the price moved before your trade landed', 'your size moving the price': 'your trade size moved the price', 'left out': 'could not be priced' };
for (const [old, now] of Object.entries(OLD)) { const t = BY_KEY.get(termKey(now)); if (t) BY_KEY.set(termKey(old), t); }
/** A term by its word or its key (or an old word); undefined for a word that is not in the glossary. */
export const termOf = (wordOrKey: string | null | undefined): Term | undefined => (wordOrKey ? BY_KEY.get(termKey(wordOrKey)) : undefined);
/** The words of one group, in order. */
export const termsIn = (g: TermGroup) => TERMS.filter((t) => t.group === g);
/** The element id of a word's row in the All terms dialog. */
export const termAnchor = (key: string) => `term-${key}`;
