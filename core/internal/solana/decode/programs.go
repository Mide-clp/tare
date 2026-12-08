package decode

// Program ids of the two pump.fun programs.
const (
	CurveProgramID    = "6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P"
	PumpSwapProgramID = "pAMMBay6oceH9fJKBRHGP5D4bD4sWpmSwMn52FMfXEA"
)

// SOL as a quote mint: the default pubkey (an older event or curve with no
// quote mint) or wrapped SOL.
const (
	DefaultPubkey = "11111111111111111111111111111111"
	WSOLMint      = "So11111111111111111111111111111111111111112"
)

// USDCMint is the USDC mint.
const USDCMint = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"

// Token2022NativeMint is the Token-2022 native mint, which stands for SOL.
const Token2022NativeMint = "9pan9bMn5HatX4EJdBwg9VgCa7Uz5HL8N1m5D3NdXejP"

// IsSOLQuote reports whether a quote mint means SOL. The empty string is a
// field the layout did not have.
func IsSOLQuote(mint string) bool {
	return mint == "" || mint == DefaultPubkey || mint == WSOLMint
}
