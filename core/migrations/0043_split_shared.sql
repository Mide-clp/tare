-- A transaction that trades several tokens against one SOL or dollar amount
-- has one swap row per token. tx_quote_raw keeps the transaction's whole
-- amount; quote_raw becomes the token's share of it (0 when the split is not
-- known), so every total that adds the rows books the amount once. The
-- engine splits the rows stored before this at its next start.
alter table swaps add column tx_quote_raw numeric(40,0);
