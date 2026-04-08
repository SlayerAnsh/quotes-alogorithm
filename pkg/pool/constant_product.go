package pool

// constantProductOut computes the output amount for a constant product (x*y=k) pool.
// Formula: amountOut = (reserveOut * amountIn) / (reserveIn + amountIn)
func constantProductOut(reserveIn, reserveOut, amountIn float64) float64 {
	return (reserveOut * amountIn) / (reserveIn + amountIn)
}
