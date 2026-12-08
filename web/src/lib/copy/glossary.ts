/**
 * The glossary: each word that Tare uses in its own sense, in four groups.
 * The key of a word is its slug ("fees and tips" is fees-and-tips). Help sentences name the word (help.ts).
 * `#/guide?term=<word or slug>` or `shell.terms = '<word or slug>'` opens All terms at the word from any page.
 */
export const WORDS = {
  'Cost words': [
    ['trading cost', 'Slippage plus fees and tips.'],
    ['slippage', 'How much more you paid than the market price at the moment you traded. On a sell, how much less you got. Made of price impact and delay.'],
    ['market price', 'The price in the same pool just before your trade, from the pool’s trades on GeckoTerminal.'],
    ['price impact', 'The part of slippage your trade’s own size caused. A bigger trade in a smaller pool has more. Jupiter shows its estimate before you swap.'],
    ['delay', 'The part of slippage from the price moving while your trade was waiting to land.'],
    ['not sure which', 'Slippage that was price impact or delay, on trades where too few other trades happened to split it.'],
    // Tare does not count the pool fee for each trade. The fee stays in the price.
    ['fees and tips', 'What you paid on top of the price: trading app fees, tips, network fees and failed transactions. Not part of slippage. The pool’s own fee is inside the price, so it is in slippage.'],
    ['trading app fee', 'What a trading app (a bot, a trading site or a wallet) takes on each trade placed through it, often 1% of the trade. Tare reads it from the payment to the app in the same transaction.'],
    ['too small to check', 'Trades under 0.01 SOL are too small to compare prices fairly. Their fees and tips are still counted.'],
    ['failed transaction', 'A transaction that did not go through, so no trade happened. It still paid its network fee and any priority fee or tip.'],
    ['share card', 'An image of one wallet’s report, to post or send. It shows the dates and the costs, nothing else.'],
    ['how sure', 'How exact in time the market price behind a number is. To the second: another trade in the same pool seconds before yours. To the minute: the pool’s price in that minute. To the hour or to the day: an older trade, compared with the prices paid in that hour or day. Its slippage is a guide.'],
    ['could not be checked', 'Nobody else traded in the pool near these trades, so there was no price to compare. Their fees are counted; nothing else is.']
  ],
  'Market words': [
    ['trade', 'One swap of one token for another, in one transaction.'], ['pool', 'One market where two tokens trade against each other.'],
    ['exchange', 'Where the trade ran: the program that holds the pool, such as Raydium, Orca or pump.fun.'], ['max slippage', 'The most slippage you agree to accept when you send a trade. Your trading app cancels the trade if it would be more.'],
    ['priority fee', 'An extra fee you pay Solana to have a trade included sooner.'], ['tip', 'An extra payment some apps add so your trade is included sooner.'],
    ['trading app', 'What the trader used to send the trade and paid for it: a bot, a trading site or a wallet. A trade with no payment to one reads "direct or unknown".']
  ],
  'Your record': [
    ['sold in full', 'A token you bought and have sold all of. Only these count in what you made or lost.'], ['profit and loss', 'What you made or lost, with slippage, fees and tips already taken off.'],
    ['exit', 'A simple way to sell each buy: after a set time (15 minutes to 24 hours), or at a price rise or fall (+50%, −30%). Exits compares eight of them with how you really sold.'], ['exit plan', 'Your own list of steps for selling a token. Tare never acts on it.'],
    ['limit', 'A number you set: largest size, share of a pool, daily loss or price impact limit.']
  ],
  'Your account': [
    ['address', 'A wallet’s public name on Solana. Anyone can read what it did. It is not a key.'],
    ['sign in', 'Proving a wallet is yours by signing a message in it. It is not a trade and costs nothing.'],
    ['share link', 'A read-only link to one wallet’s report. It stops working after 30 days, and you can turn it off sooner.'],
  ]
} as const satisfies Record<string, readonly (readonly [string, string])[]>;

export type TermGroup = keyof typeof WORDS;
export const GROUPS = Object.keys(WORDS) as TermGroup[];
export type Term = { key: string; word: string; meaning: string; group: TermGroup };

/** The key of a word: lower case, with each run of other characters as one hyphen.
 *  It matches slugOf in the platform, so links match. */
export const termKey = (w: string) => w.toLowerCase().replace(/'/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
export const TERMS: Term[] = GROUPS.flatMap((group) => WORDS[group].map(([word, meaning]) => ({ key: termKey(word), word, meaning, group })));
const BY_KEY = new Map(TERMS.map((t) => [t.key, t]));
/** Old words that still open their term. Older links and marks use them. */
const OLD: Record<string, string> = { timing: 'delay', 'your size moving the price': 'price impact', 'fair price': 'market price', 'your trade size moved the price': 'price impact', 'the price moved before your trade landed': 'delay', 'size or waiting, can\'t tell which': 'not sure which', cost: 'trading cost', 'slippage setting': 'max slippage', 'left out': 'could not be checked', 'could not be priced': 'could not be checked', // copy-lint-ignore: an old word kept so old links still reach the term
  'too small to measure': 'too small to check', 'closed trade': 'sold in full', 'trading bot fee': 'trading app fee', app: 'trading app' };
for (const [old, now] of Object.entries(OLD)) { const t = BY_KEY.get(termKey(now)); if (t) BY_KEY.set(termKey(old), t); }
/** A term by its word, its key or an old word; undefined for a word not in the glossary. */
export const termOf = (wordOrKey: string | null | undefined): Term | undefined => (wordOrKey ? BY_KEY.get(termKey(wordOrKey)) : undefined);
/** The words of one group, in order. */
export const termsIn = (g: TermGroup) => TERMS.filter((t) => t.group === g);
/** The element id of the row of a word in the All terms dialog. */
export const termAnchor = (key: string) => `term-${key}`;
