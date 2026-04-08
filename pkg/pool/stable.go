package pool

// stableSwapSlippageFactor represents the minimal slippage for stable pools.
// Stable pools have tighter spreads compared to constant product pools.
const stableSwapSlippageFactor = 0.001

// stableSwapOut computes the output amount for a simplified stable swap pool.
// Uses the constant product formula with a tighter spread factor to approximate
// the low-slippage behavior of stableswap curves.
// Formula: amountOut = (reserveOut * amountIn) / (reserveIn + amountIn) * (1 - slippageFactor)
func stableSwapOut(reserveIn, reserveOut, amountIn float64) float64 {
	base := (reserveOut * amountIn) / (reserveIn + amountIn)
	return base * (1 - stableSwapSlippageFactor)
}
