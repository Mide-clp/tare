/**
 * Help words: the one plain sentence a help mark or dotted word opens, and the glossary word it links to. Ported
 * verbatim from the designer's copy file, docs/design/prototype/js/copy.js (`help`, `patterns`, `values`); where every
 * mark goes is docs/design/HELP.md, the rules docs/design/HANDOFF.md section 4, Help marks. Components never write
 * these words: they look a label up here (helpKey) or name a key (typed: a key that is not here is a type error).
 *
 * Keys are the label as the user sees it; the most specific wins: 'screen:kind:Label', then 'screen:Label', then
 * 'kind:Label', then 'Label'. Kinds: heading, column, legend, axis, badge, figure. Screens are the route ids (costs,
 * wallet, token, planner, start, account, sources, admin). Labels that carry a figure or a name ("Where the 5.20 SOL
 * went") match PATTERNS; labels that are data (token names, dates, ids) match VALUES and take no mark.
 * Each entry: [sentence, glossary word or null].
 *
 * Tare's own labels the designer has no sentence for yet sit in the last block, each marked
 * `// draft: awaiting designer`. When copy.js changes, port it again and drop any draft it now covers.
 */
export const HELP = {
  /* ---- shared: the cost split, wherever it shows (product review 1, wording table rows 1 to 11). The parts, in
     their order: slippage (price impact, delay, not sure which), then fees and tips; cost terms deck 5 Dec. ---- */
  'Slippage': ['How much more you paid than the market price at the moment you traded. On a sell, how much less you got.', 'slippage'],
  'Price impact': ['Your trade’s own size moved the price. Smaller trades, or bigger pools, have less. The same price impact Jupiter shows before you swap.', 'price impact'],
  'planner:Price impact': ['Your trade’s own size would move the price. Smaller trades, or bigger pools, have less.', 'price impact'],
  'Delay': ['The price moved while your trade was waiting to land. It costs most when many people trade at once.', 'delay'],
  'planner:Delay': ['The price can move while your trade is waiting to land.', 'delay'],
  'Not sure which': ['Slippage that was price impact or delay. Too few other trades at that moment to split it.', 'not sure which'],
  'Slippage, fees and tips': ['What trading itself took from you: slippage (paying more than the market price), plus fees and tips.', 'trading cost'],
  'Market price': ['The price in the same pool just before your trade.', 'market price'],
  'At the market price': ['What this trade would have given you at the market price.', 'market price'],
  'At market prices you would have got': ['What your trades would have given you at market prices, with no slippage or fees.', 'market price'],
  'At the market price you would get': ['What you would get at today’s market price, with no slippage or fees.', 'market price'],
  'Left out, no market price': ['Trades with no market price to compare against. They are listed with the reason and are in no total.', 'could not be checked'],
  'costs:From the market price': ['How far each price was from the market price, in percent.', 'market price'],
  'Price impact limit': ['The most price impact you will accept before Tare warns you.', 'limit'],
  'Network fees and tips': ['What you paid Solana, and any tip you added to go through sooner.', 'fees and tips'],
  // The old labels, until every screen prints the new ones.
  // The pool's fee is not counted per trade yet, so the sentence says where it is (PRODUCT-VOICE, fees and tips).
  'Fees and tips': ['What you paid on top of the price: trading app fees, tips, network fees and failed transactions. Not part of slippage. The pool’s own fee is inside the price, so it is in slippage.', 'fees and tips'],
  'Trading app fees': ['What the trading app took on the trades placed through it, read from the payment to it in the same transaction.', 'trading app fee'],
  'Trading app fee': ['What the trading app took on this trade, read from the payment to it in the same transaction.', 'trading app fee'],
  'Network fees': ['Solana’s own fee for every transaction, with any priority fee paid to be included sooner.', 'fees and tips'],
  'Tips': ['SOL paid to a validator or a sending service so trades landed sooner.', 'tip'],
  'Failed transactions': ['Transactions that did not go through. No trade happened, but each still paid its fees.', 'failed transaction'],
  'Too small to check': ['Trades under 0.01 SOL are too small to compare prices fairly. Their fees and tips are still counted.', 'too small to check'],
  'Image size': ['Wide fits posts and link previews. Square fits chats and stories.', 'share card'],
  'Cost': ['What this trade lost to slippage, fees and tips.', 'trading cost'],
  'Costs': ['What costs took from these trades, in SOL.', 'cost'],
  '% of trade': ['The cost as a share of the trade’s size, so trades of different sizes compare.', 'cost'],
  'Pool': ['The market your trade went through.', 'pool'],
  'Exchange': ['The program that ran the trade, such as Raydium or Orca.', 'exchange'],
  'Size': ['How much SOL the trade was worth.', null],
  'When': ['When it happened, in your own time zone.', null],
  'Trade': ['One swap of one token for another.', 'trade'],
  'Sample data': ['These pages show a sample wallet with a month of real trades, so you can try Tare. Nothing here is your money.', 'sample wallet'], // draft: awaiting designer
  'Example': ['A sample wallet with a month of real trades, shown so you can see what Tare tells you before you check your own.', 'sample wallet'], // draft: awaiting designer
  'Sample wallet': ['A sample wallet with a month of real trades, so you can try Tare without your own.', 'sample wallet'],

  /* ---- how sure ---- */
  'Very sure': ['Other trades landed within seconds of yours, so the market price is close.', 'how sure'],
  'Fairly sure': ['Other trades landed within a minute of yours, so the market price is near.', 'how sure'],
  'Rough': ['Few trades near yours, so the market price is the minute’s average. Treat the slippage as a guide.', 'how sure'],
  'Could not be checked': ['Nobody else traded in the pool near these trades, so there was no price to compare. Their fees are counted; nothing else is.', 'could not be checked'],
  'How sure': ['How close the market price behind this number is, from very sure to rough.', 'how sure'],

  /* ---- Check a wallet ---- */
  'start:Example': ['A sample wallet with a month of real trades, shown so you can see what Tare tells you before you check your own.', 'sample wallet'], // draft: awaiting designer

  /* ---- Your wallet ---- */
  'Your tokens': ['Every token you bought or sold, and what you made or lost on each.', null],
  'wallet:Made': ['What you made or lost on tokens you bought and then sold in full. Tokens you still hold are not in it.', null],
  'Still holding?': ['Whether you still hold this token or have sold all of it.', null],
  'wallet:Trades': ['How many times you bought or sold this token.', 'trade'],
  'You paid': ['The SOL you spent buying this token, with the fees and tips on its trades.', null],
  'You sold for': ['The SOL you got from selling this token.', null],
  'Made or lost': ['What you got from selling, less what you paid. "Not sold yet" means you still hold some. "Not counted" means the token was sent to you.', null],
  'Tokens fell in price': ['What you lost because these tokens were worth less when you sold than when you bought.', null],
  'Tokens rose in price': ['What you made because these tokens were worth more when you sold than when you bought.', null],
  'You kept': ['What you made on these tokens after slippage, fees and tips.', null],
  'You lost': ['What you lost on these tokens, with slippage, fees and tips included.', null],
  'Trading costs, SOL': ['What trading this token cost you in slippage, fees and tips, in SOL.', 'trading cost'],
  'Trading costs on this token': ['What trading this token cost you in slippage, fees and tips, in SOL.', 'trading cost'],
  'Costs took': ['What costs took out of these trades, in SOL.', 'cost'],

  'What it is': ['What kind of address the wallet traded with, where Tare knows.', 'address'],
  'Wallet': ['The address on the other side.', 'address'],
  'Paid, SOL': ['What that kind of fee or tip came to in the dates shown, in SOL.', 'fees and tips'],
  'wallet:Fees and tips': ['Every fee and tip this wallet paid in the dates shown, by kind.', 'fees and tips'],
  'Wallets traded with': ['The addresses this wallet sent to or received from most.', 'address'],

  /* ---- What it cost ---- */
  'Your trades': ['Every trade in these dates, newest first. Click one to see what it cost.', 'trade'],
  'Where the costs went': ['How the cost splits: price impact, delay, and fees and tips.', 'trading cost'],
  'Where the cost went': ['Each trade’s cost, split into price impact, delay and fees and tips, in the same colours as above.', 'cost'],
  'Trade size, SOL': ['How big each trade was, in SOL. Bigger trades sit further right.', null],
  'costs:Cost': ['What each trade lost to slippage, fees and tips, in SOL.', 'cost'],
  'costs:figure:Cost': ['What this trade lost to costs, in SOL and as a share of the trade.', 'cost'],
  'planner:axis:Trade size, SOL': ['The size you might trade, in SOL. Further right is bigger.', null],
  'costs:axis:Cost': ['How much each trade lost to costs, as a share of the trade. Higher dots cost more.', 'cost'],
  'Cost, SOL': ['Costs in SOL for each group.', 'cost'],
  'Cost, %': ['Costs as a share of what each group traded.', 'cost'],
  'Trading cost': ['What slippage, fees and tips took, in these dates.', 'trading cost'],
  'Trades your size, typical cost': ['What trades about this size usually cost in this pool. Compare yours with it.', 'cost'],
  'Pool fee': ['The fee the pool charges every trade.', 'fees and tips'],
  'Network fee': ['Solana’s own fee for the transaction.', 'fees and tips'],
  'Priority fee': ['An extra fee paid to Solana to be included sooner.', 'priority fee'],
  'Tip': ['SOL paid so this trade landed sooner.', 'tip'],
  'Price record': ['A code for the prices Tare used. Quote it if you ask anyone to check this number.', null],
  'costs:figure:Trade': ['The trade’s own id on Solana, so you can look it up anywhere.', 'trade'],
  'column:Trade': ['Whether you bought or sold, and which token.', 'trade'],

  /* ---- One token ---- */
  'Price': ['The token’s price in these dates, in SOL.', null],
  'token:Price': ['The token’s price in these dates, in SOL, with your trades on it.', null],
  'Traded': ['How much of this token you traded in these dates, in SOL.', null],
  'Your typical trade cost': ['Half your trades in this token cost more than this share of the trade, half cost less.', 'cost'],
  'A typical trade cost': ['The middle cost of your trades in this token: half cost more, half less.', 'cost'], // kept: One token's panel still prints this label; copy.js now calls it "A trade in the middle cost"
  '5 min later, typically': ['How the price usually moved in the 5 minutes after your trades.', null],
  '1 hour later, typically': ['How the price usually moved in the hour after your trades.', null],
  '2 hours later, typically': ['How the price usually moved in the 2 hours after your trades.', null],
  '1 day later, typically': ['How the price usually moved in the day after your trades.', null],
  '2 hours later': ['How the price moved in the 2 hours after this trade. Green means it went your way.', null],
  '1 day later': ['How the price moved in the day after this trade. Green means it went your way.', null],
  'Size of the pool': ['How much money sits in the token’s main pool. Bigger pools move less when you trade.', 'pool'],
  'Token address': ['The token’s public id on Solana. Check it matches before you trade.', 'address'],
  'Your token trades': ['Every trade of this token in these dates.', 'trade'],

  /* ---- Profit and loss ---- */
  'Buys, split': ['The buys since sold, split by how long they were held, their size or the time of day. Each group shows what it made or lost.', 'sold in full'],
  'Where it went': ['The three groups of buys that made or lost the most SOL, for better or worse. Each holds at least 10 buys.', 'sold in full'],
  'Against a simple rule': ['What every buy would have made if it had been sold 2 hours later, with the same slippage, fees and tips. A yardstick for the selling, not advice.', 'simple rule'],
  // T6, from the designer's copy.js (5 Dec)
  'What the trading apps charged': ['What each trading app took from this wallet’s trades, beside the rate it publishes. Then what Jupiter’s own swap would have charged for the same trades.', null],
  'Paid to it': ['The fees this trading app took on these trades, read from the trades on Solana.', null],
  'Rate paid': ['What the app took, as a share of the SOL traded through it.', null],
  'Its own rate': ['The fee the app says it charges on its own pages, with the page and the day it was read below. Assumed when it could not be read.', null],
  'At Jupiter': ['What the same trades would have paid at Jupiter’s published rates: 0.1%, or 0.5% on tokens under a day old.', null],
  'Less': ['How much less the same trades would have paid at Jupiter.', null],
  'Trades through it': ['Trades through this app in these dates, counted as What it cost counts them.', null],
  'Trading app': ['The bot or site a trade went through, named from the fee paid to it. "Direct or unknown" means no fee to a known app was found.', 'trading app'],
  'Bought': ['When this buy landed, in your time zone.', null],
  'Sold': ['When the last of it was sold, in your time zone.', null],
  'Held for': ['From the buy to the sale of the last of it.', null],
  'Put in, SOL': ['The SOL that went into this buy.', null],
  'Made or lost on it': ['What its sale brought in, less what the buy took and the fees and tips on both.', 'sold in full'],
  'Trading costs on it, SOL': ['Slippage, fees and tips on this buy and its sale. "Not known" when one of their prices could not be checked.', 'trading cost'],
  'Where the money went': ['How your result splits by exchange, size, time of day or token.', 'profit and loss'],
  'Running total': ['Your result so far, adding each trade in turn.', 'profit and loss'],
  'Trades that made money': ['How many of your sales made money once slippage, fees and tips are taken off.', 'sold in full'],
  'A typical trade': ['What one trade usually made or lost, once slippage, fees and tips are taken off.', null],
  'Likely range of a typical trade': ['Where a typical trade’s result most likely lies. A wide range means few trades.', null],
  'From a high to the low after it': ['The biggest drop in your running total in the dates shown.', null],
  'Deepest fall': ['The biggest drop in your running total in the dates shown.', null],

  /* ---- You against a simple rule ---- */
  'Buys compared': ['Your buys in the dates shown, each compared with the simple rule.', 'simple rule'],
  'Sell 2 hours after each buy': ['The simple rule: sell everything 2 hours after each buy. A yardstick for your own selling.', 'simple rule'],
  'You made': ['What your own selling made on this buy, after slippage, fees and tips.', null],
  'The rule': ['What selling 2 hours after the buy would have made.', 'simple rule'],
  'Difference': ['You minus the rule. Above zero, you did better.', null],
  'Small sample': ['Too few buys to be sure. Read the result as a sign, not proof.', null],
  'What you made': ['What your own selling made, after slippage, fees and tips.', null],
  'On the buys compared, you made': ['What your own selling made on the buys the rule is compared with, after slippage, fees and tips.', null],
  'The rule would have made': ['What selling 2 hours after each of the same buys would have made.', 'simple rule'],
  'What the rule would have made': ['What the simple rule would have made from the same buys.', 'simple rule'],
  'You did better by': ['How much more you made than the simple rule.', 'simple rule'],
  'Buys left out': ['Buys Tare could not price, so they are not compared.', 'could not be checked'],
  'Likely range of the difference': ['Where the true difference most likely lies. If it crosses zero, the rule might be as good.', null],

  /* ---- Your exits ---- */
  'Targets in the plan': ['The steps of your exit plan for this token. Tare checks them; it never sells for you.', 'exit plan'],
  'Targets': ['The steps of your exit plan.', 'exit plan'],
  'Exit step': ['One step of your plan: sell this much when the price reaches this multiple of your average buy price.', 'exit plan'],
  'Sell': ['How much the step said to sell.', 'exit plan'],
  'At': ['The price multiple, against your average buy price, where the step sells.', 'exit plan'],
  'How it went': ['Whether you sold as the step said, early, late or not at all.', 'exit plan'],
  'Sold at': ['The multiple you actually sold at.', null],
  'exits:Late': ['How long after the target was reached you sold.', null],
  'On plan': ['Sold when the step said.', 'exit plan'],
  'Sold early': ['Sold before the step’s target was reached.', 'exit plan'],
  'Missed': ['The target was reached and you did not sell.', 'exit plan'],
  'Waiting': ['The target has not been reached yet.', 'exit plan'],
  'exits:axis:Price': ['The token’s price as a multiple of what you paid: 2× means it doubled.', 'exit plan'],
  'Still held': ['How much of the token you still hold.', null],
  'exits:Now': ['The token’s price now, as a multiple of your average buy price.', null],
  'Average buy price': ['What you paid per token on average. The plan’s targets are multiples of it.', null],
  'Plan version': ['Each change to the plan is kept, so you can see what it said when you sold.', 'exit plan'],
  'exits:Last trade': ['The price of your latest trade in this token, as a multiple of your average buy price. Tare uses your own trades, not a market feed.', null], // draft: awaiting designer
  'exits:Planned price': ['The price this target sells at: its multiple times your average buy price, in SOL per token.', 'exit plan'], // draft: awaiting designer
  'exits:Price got': ['What your sell got per token, in SOL.', null], // draft: awaiting designer
  'exits:Share sold': ['How much of what you bought this sell sold.', null], // draft: awaiting designer
  'exits:Why': ['Why the sell matched no target: it came before the price reached one, or after every target was sold.', 'exit plan'], // draft: awaiting designer
  'Sales off the plan': ['Sales of this token that matched no target in the plan.', 'exit plan'], // draft: awaiting designer

  /* ---- Unexpected moves ---- */
  'Flagged moves': ['Things in your wallet that were not trades and may need a look.', null],
  'What to look at': ['The moves that may need you to act.', null],
  'moves:State': ['Whether this needs you now, looks harmless, or is something Tare knows.', null],
  'What happened': ['The move, in plain words.', null],
  'To look at': ['Moves that may need you.', null],
  'moves:What': ['Which of the four kinds of move this is.', null], // draft: awaiting designer
  'moves:Known': ['Marked as known on this report. It stays listed but no longer counts as needing a look.', null], // draft: awaiting designer
  'Look now': ['This could cost you. Look at it today.', null],
  'Probably harmless': ['Unusual but unlikely to cost you. Nothing needs doing.', null],
  'Known': ['Tare knows this address or program. Nothing needs doing.', null],
  'Open permission': ['You let another address spend one of your tokens. That stays open until you take it back.', 'address'],
  'An open permission': ['Another address can still spend one of your tokens.', 'address'],
  'Sent to a new address': ['SOL or tokens went to an address this wallet never used before.', 'address'],
  'A send to a new address': ['SOL or tokens went to an address this wallet never used before.', 'address'],
  'Tokens sent without asking': ['Tokens that arrived without being asked for. Often bait: leave them alone.', null],
  'An unknown program': ['A program Tare does not know was called by your wallet.', null],
  'Unknown program': ['A program Tare does not know was called by your wallet.', null],

  /* ---- Plan a trade ---- */
  'What each size would cost': ['The estimated cost at each trade size, so you can pick a cheaper one.', 'cost'],
  'Where the cost goes': ['The estimate split into price impact, delay, and fees and tips.', 'trading cost'],
  'Of the trade': ['The estimated cost as a share of the trade.', 'cost'],
  'Likely range': ['Where the real cost will most likely fall.', 'cost'],
  'You would get about': ['What you would likely get, after slippage, fees and tips.', null],
  'In one trade': ['The estimated cost if you trade it all at once.', 'cost'],
  'Splitting saves': ['What splitting the trade into smaller ones would likely save.', 'cost'],
  'Largest size': ['The largest single trade your limits allow.', 'limit'],
  'Share of the pool': ['How big your trade is next to the pool. Above a few percent, costs climb fast.', 'pool'],
  'Daily loss': ['The most you allowed yourself to lose in a day.', 'limit'],
  'Chance it goes through': ['How likely the trade lands at your max slippage.', 'max slippage'],
  'Cost under 1%': ['Whether the estimated cost stays under 1% of the trade.', 'cost'],
  'Price you would get': ['The price on offer right now for this trade.', null],
  'planner:Difference': ['How far the price on offer is from the market price.', 'market price'],
  'Ok': ['Within your limit.', 'limit'],
  'planner:Size': ['The trade size this row estimates.', null],
  'planner:Cost': ['What a trade of this size would likely cost, in SOL.', 'cost'],

  /* ---- Check a token ---- */
  'Every check': ['Each safety check run on this token, with what was found.', null],
  'Result': ['Whether it passed, needs care, failed, or could not be checked.', null],
  'Failed': ['A problem that could cost you money. Read it before you trade.', null],
  'Warning': ['Something to be careful about. It may be fine.', null],
  'Passed': ['Nothing wrong found.', null],
  'Not checked': ['Tare could not run this check, so it says nothing either way.', null],
  'Avoid': ['At least one check failed in a way that could cost you money.', null],
  'Solana': ['Checks read straight from the token’s record on Solana.', null],
  'CoinGecko': ['Checks read from CoinGecko’s market data.', null],
  'Launch data': ['Checks that need data from the token’s launch, which Tare does not have yet.', null],
  'Other services': ['Checks other safety services run that Tare does not.', null],

  /* ---- Your limits ---- */
  'Your limits': ['The numbers you set for yourself. Tare warns you before a trade crosses one.', 'limit'],
  'Largest trade': ['The largest single trade you allow yourself, in SOL.', 'limit'],
  'Share of a pool': ['The largest share of a pool one trade may be.', 'limit'],
  'Trades over a limit': ['Trades in the dates shown that went over one of your limits.', 'limit'],
  'Limit': ['Which of your limits it went over.', 'limit'],
  'The trade': ['What the trade came to.', null],
  'Limit was': ['What your limit was at the time.', 'limit'],
  'Over': ['This trade went over a limit.', 'limit'],
  'Practice mode': ['While it is on, Plan a trade builds and checks each order but does not open your wallet.', 'practice mode'],
  'Place this trade': ['Tare checks the order, then opens it in your own wallet, where you approve it. One trade at a time.', 'place a trade'],
  'The order': ['What would go to your wallet: the side, the token, the size and the pools it goes through.', null],
  'Inside your limits': ['Whether this trade stays inside every limit you set.', 'limit'],
  'Trial run': ['A test of the order on Solana that changes nothing, run before your wallet opens.', 'trial run'],
  'limits:Over': ['Trades went past this limit in the dates shown.', 'limit'], // draft: awaiting designer
  'limits:The trade': ['How far the trade went: its size, its share of the pool or its price impact. For daily loss, what the day lost.', 'limit'], // draft: awaiting designer
  'Set at': ['The limit the trade is weighed against.', 'limit'], // draft: awaiting designer
  'limits:Trading cost': ['What slippage, fees and tips took on this trade.', 'trading cost'], // draft: awaiting designer
  'Not saved': ['A change made here that is not saved yet. Nothing uses it until it is saved.', 'limit'], // draft: awaiting designer
  'Over the limit': ['This size goes past a limit on Your limits. Tare still estimates it, and nothing is blocked.', 'limit'], // draft: awaiting designer

  /* ---- Ready for bigger trades? ---- */
  'All eight': ['The eight things Tare looks for before it calls you ready for a bigger size.', null],
  'ready:State': ['In place, or not yet.', null],
  'In place': ['This one is met.', null],
  'Not yet': ['This one is not met yet.', null],
  'Record': ['The id of this check, so it can be looked up again.', null],
  'A month of trading history': ['Tare needs a month of your trades to judge your costs.', null],
  'Your usual trades cost under 1.5%': ['Your trades at your usual size cost little.', 'cost'],
  '10 SOL trades cost under 2%': ['A trade of the bigger size would cost little in the pools you use.', 'cost'],
  'Placed one planned trade and it landed near its estimate': ['A trade you planned here and placed from your wallet cost close to the estimate. Placing trades from Tare is coming soon.', 'place a trade'],
  'No trades over your limits for 14 days': ['You kept to your own limits for two weeks.', 'limit'],
  'Tried practice mode': ['You have planned a trade in practice mode, so you know what Tare checks before your wallet opens.', 'practice mode'],
  'No unexpected moves left open': ['Nothing in Unexpected moves still needs you.', null],
  'What it takes': ['What each thing needs.', null],
  'ready:You have': ['Where your own record stands.', null],
  'At least 100 trades with a market price': ['Enough checked trades for the numbers to mean something.', 'market price'], // copy.js, with "priced" and "figures" in today's words
  'An exit plan for every token held': ['Every token still held has a written plan for when to sell. Tare never sells; the plan is yours to follow.', 'exit plan'],
  'Made one planned trade in your own wallet, and it landed near its estimate': ['A trade planned in Tare, made in your own wallet, whose cost came within 0.25% of the estimate.', 'trading cost'],
  'ready:Trades of this size cost under 2%': ['Your own trades near this size cost little, so a bigger trade is less of a jump.', 'trading cost'], // draft: awaiting designer
  'ready:It has': ['Where this wallet’s own record stands.', null], // draft: awaiting designer
  'Still to do': ['The checks not in place yet, each with the page that helps.', null], // draft: awaiting designer

  /* ---- Where the data comes from ---- */
  'Where your numbers come from': ['Every number in Tare comes from Solana or CoinGecko. Here is which.', null],
  'Prices': ['Every price comes from CoinGecko’s market data.', null],
  'Checked against CoinGecko': ['Tare’s own numbers compared with CoinGecko’s, to catch mistakes.', null],
  'sources:Your trades': ['Your trades come from your wallet’s own record on Solana.', 'trade'],

  /* ---- Account ---- */
  'Your wallets': ['The wallets you keep in Tare. Only you see a private one.', 'address'],
  'Save another wallet': ['Add a wallet to follow. Saving reads its record; it never needs a key.', 'address'],
  'Address': ['The wallet’s public name on Solana. It is not a key.', 'address'],
  'Who can see it': ['Private: only you. Public: anyone with the address can open its report.', null],
  'account:Trades': ['How many trades Tare has read for this wallet.', 'trade'],
  'account:Cost': ['What trading cost this wallet in the last month: slippage, fees and tips.', 'trading cost'],
  'Private': ['Only you can see this wallet in Tare.', null],
  'Public': ['Anyone with the address can open this wallet’s report.', null],
  'Share links': ['Read-only links to one wallet’s report. They expire, and you can take them back.', 'share link'],
  'Ended': ['The link no longer works.', 'share link'],
  'Open': ['The link still works.', 'share link'],

  /* ---- Admin (operator) ---- */
  'admin:State': ['Whether the task ran on time.', null],
  'On time': ['The task ran when it should.', null],
  'Late': ['The task has not run when it should.', null],
  'Usage today': ['Who used Tare today and how much.', null],
  'Blocked': ['This user is blocked from Tare.', null],
  'Plan': ['The CoinGecko plan the service pays for.', null],
  // copy-lint-ignore: the operator's Admin labels; the CoinGecko plan counts by calendar month
  'This month': ['CoinGecko calls used this month.', null],
  'Today': ['CoinGecko calls used today.', null],
  // copy-lint-ignore: as above
  'Left this month': ['CoinGecko calls left before the plan runs out.', null],
  'Answering': ['The service answers, with the time it took.', null],
  'admin:Open': ['New wallet reads are open. Pause for everyone closes them.', null],
  'New reads': ['Whether Tare is taking new wallets to read.', null],
  'Database': ['Where Tare keeps its records.', null],

  /* ---- Tare's own: labels on the built screens that copy.js does not have yet ---- */
  // Drafts: each awaits the designer's sentence; replace it when HELP.md has one.
  'costs:You traded': ['The SOL value of every trade Tare checked, buys and sells together. Every percent on this page is a share of this.', 'trade'], // draft: awaiting designer
  'Trades checked': ['Trades Tare could compare with the market price. Only these have slippage.', 'market price'], // draft: awaiting designer
  'Still being checked': ['Tare is still getting prices for these trades. They are added when it has them.', 'market price'], // draft: awaiting designer
  'costs:Your typical cost': ['Half your trades of this size cost more than this, half cost less.', 'cost'], // draft: awaiting designer
  'costs:Trades your size compared': ['How this trade’s cost compares with your other trades of about the same size.', 'cost'], // draft: awaiting designer
  'costs:Prices in your trade\'s block': ['Other trades in the same pool at the same moment as yours: the prices the market saw then.', 'market price'], // draft: awaiting designer
  'wallet:SOL in': ['SOL that came into this wallet that day.', null], // draft: awaiting designer
  'wallet:SOL out': ['SOL that left this wallet that day.', null], // draft: awaiting designer
  'wallet:Balance at the end of each day': ['How much SOL the wallet held when each day closed.', null], // draft: awaiting designer
  'wallet:In and out, SOL': ['How much SOL came into and went out of the wallet each day.', null], // draft: awaiting designer
  'wallet:Balance, SOL': ['How much SOL the wallet held at the end of each day.', null], // draft: awaiting designer
  'wallet:Still held, at today’s price': ['What the tokens you still hold are worth at the price now.', null], // draft: awaiting designer
  'wallet:Came in': ['SOL that came into the wallet.', null], // draft: awaiting designer
  'wallet:Went out': ['SOL that left the wallet.', null], // draft: awaiting designer
  'wallet:Network fees and tips': ['What the network and the validators were paid to carry your transactions.', 'fees and tips'], // draft: awaiting designer
  'wallet:Balance at the end of the day': ['How much SOL the wallet held when the day closed.', null], // draft: awaiting designer
  'wallet:Each time, on average': ['The usual amount paid per transaction.', 'fees and tips'], // draft: awaiting designer
  'wallet:Share of all fees and tips': ['This kind’s part of everything the wallet paid in fees and tips.', 'fees and tips'], // draft: awaiting designer
  'wallet:Got from it': ['SOL this address sent to your wallet.', 'address'], // draft: awaiting designer
  'wallet:Sent to it': ['SOL your wallet sent to this address.', 'address'], // draft: awaiting designer
  'Transactions read': ['Transactions Tare has read from the wallet so far.', null], // draft: awaiting designer
  'Trades found': ['How many of those transactions were trades. Sends and other moves are not trades.', 'trade'], // draft: awaiting designer
  'Prices checked': ['Trades Tare has compared with the market price.', 'market price'], // draft: awaiting designer
  'What costs took': ['What your size, the wait and fees took from these trades, in SOL.', 'cost'], // draft: awaiting designer
  'token:Now': ['The token’s market price now.', null], // draft: awaiting designer
  'token:Market price, first to last trade': ['How the market price changed between your first and last trade in this token.', null], // draft: awaiting designer
  'Trades not checked': ['Trades Tare could not compare with the market price. Only their fees are in these numbers.', 'could not be checked'], // draft: awaiting designer
  'planner:Buys among them': ['How many of the trades used were buys.', 'trade'], // draft: awaiting designer
  'planner:Sells among them': ['How many of the trades used were sells.', 'trade'], // draft: awaiting designer
  'planner:Within them': ['Other people traded this size lately, so the estimate is on firm ground.', null], // draft: awaiting designer
  'planner:Larger than any': ['Nobody traded this much lately, so the real cost may be higher.', null], // draft: awaiting designer
  'planner:Trades used':['Your past trades in this token that the estimate is built on.', 'trade'], // draft: awaiting designer
  'sources:State': ['Whether the source answered the last time Tare asked.', null], // draft: awaiting designer
  'sources:Does CoinGecko see the same trades?': ['Tare’s list of your trades checked against CoinGecko’s record of the same pools.', 'trade'], // draft: awaiting designer
  'sources:Agree': ['How closely the two lists match.', null], // draft: awaiting designer
  'sources:Does CoinGecko get the same profit?': ['For each token you sold, Tare’s number for what you made beside CoinGecko’s. Big gaps are worth a look.', null], // draft: awaiting designer
  'sources:Tokens compared': ['Tokens that both Tare and CoinGecko have a profit number for.', null], // draft: awaiting designer
  'sources:Tare\'s figure': ['What you made or lost on this token’s sales, by Tare’s count.', null], // draft: awaiting designer
  'sources:CoinGecko\'s figure': ['What you made or lost on this token’s sales, by CoinGecko’s count.', null], // draft: awaiting designer
  'sources:Tokens worth a look': ['Tokens where the two profit numbers differ by more than a little.', null], // draft: awaiting designer
  'account:Report': ['Whether this wallet’s report is ready, being read or stuck.', null], // draft: awaiting designer
  'account:Wallets you checked': ['Wallets you have looked up from this browser.', null], // draft: awaiting designer
  'account:Wallets you can still check this hour': ['How many more wallets you can look up before the hour is out.', 'limit'], // draft: awaiting designer
  'account:Wallets you can still check today': ['How many more wallets you can look up before the day is out.', 'limit'], // draft: awaiting designer
  'admin:Calls today': ['Requests sent to this source since the start of today.', null], // draft: awaiting designer
  'admin:Share of all calls today': ['This caller’s part of every call made today.', null], // draft: awaiting designer
  'admin:Users': ['Accounts that have signed in at least once.', null], // draft: awaiting designer
  'admin:Pool trade history': ['Whether the CoinGecko plan includes past trades for each pool. Tare needs them to find the market price.', 'market price'], // draft: awaiting designer
  'admin:Node': ['The Solana node Tare reads the chain from.', null], // draft: awaiting designer

  /* ---- Check a token: the result and verdict words the built page uses ---- */
  'safety:Not known': ['Tare could not run this check, so it says nothing either way.', null], // HELP.md "Not checked", the word the page shows
  'safety:Be careful': ['At least one check found something to be careful about. It may be fine.', null], // draft: awaiting designer
  'safety:No problems found': ['None of the checks Tare could run found a problem. It does not mean the token is safe.', null], // draft: awaiting designer
} as const satisfies Record<string, readonly [string, string | null]>;

export type HelpKey = keyof typeof HELP;
export type HelpKind = 'heading' | 'column' | 'legend' | 'axis' | 'badge' | 'figure';

/** Labels that carry a figure or a name, mapped to the key they use. */
const PATTERN_SRC: [string, HelpKey][] = [
  ['^Where the [\\d.,]+ SOL went$', 'Where the costs went'],
  ['^You (made|lost) [\\d.,]+ SOL$', 'wallet:Made'],
  ['^\\d+ wallets?$', 'Wallets traded with'],
  ['^[\\d.,]+ SOL$', 'wallet:Fees and tips'],
  ['^\\d+ of \\d+ in place$', 'All eight'],
  ['^\\d+ links? open$', 'Share links'],
  ['^Your [A-Z]{2,6} trades$', 'Your token trades'],
  ['^Ended ', 'Ended'],
  ['^Answering', 'Answering'],
  ['^Sell .* at [\\d.]+×$', 'Exit step'],
  ['^On the \\d+ buys compared, you made$', 'On the buys compared, you made'],
  ['^Over (the|your) limits?: ', 'Over the limit'],
];
export const PATTERNS: [RegExp, HelpKey][] = PATTERN_SRC.map(([p, k]) => [new RegExp(p), k]);
/** Labels that are data, not labels: deliberately no mark. */
export const VALUES: RegExp[] = ['^[A-Z]{2,6}$', '^[A-Z]{2,6}, ', '^[A-Z]{2,6}(Very sure|Fairly sure|Rough|Avoid)', '^\\d{1,2} [A-Z][a-z]+ \\d{4}$', '^[uv]·', '^Tare( \\d|$)', ' / ', '^(Buy|Sell) [A-Z]{2,6}', '^In \\d+ trades of', '^Limits'].map((p) => new RegExp(p));

const clean = (t: string | null | undefined) => String(t ?? '').replace(/\s+/g, ' ').trim();
export const isHelpKey = (k: string | null | undefined): k is HelpKey => !!k && Object.hasOwn(HELP, k);
/** The key for a label as shown, most specific first (copy.js's rule); undefined when it has no sentence. */
export function helpKey(label: string | null | undefined, screen?: string | null, kind?: HelpKind | null): HelpKey | undefined {
  const t = clean(label);
  if (!t || t.length > 60 || VALUES.some((re) => re.test(t))) return undefined;
  const sc = screen ?? '';
  for (const k of [kind && `${sc}:${kind}:${t}`, `${sc}:${t}`, kind && `${kind}:${t}`, t]) if (k && isHelpKey(k)) return k;
  for (const [re, k] of PATTERNS) if (re.test(t)) return k;
  return undefined;
}
/** The entries as the platform's help context takes them (App.svelte hands them to setHelp). */
export const HELP_ENTRIES: Record<string, { text: string; term?: string }> = Object.fromEntries(
  Object.entries(HELP).map(([k, [text, term]]) => [k, term ? { text, term } : { text }]),
);
