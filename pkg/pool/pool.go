package pool

import (
	"errors"
	"fmt"
)

// PoolType represents the type of AMM pool.
type PoolType int

const (
	ConstantProduct PoolType = iota
	StableSwap
)

func (pt PoolType) String() string {
	switch pt {
	case ConstantProduct:
		return "constant_product"
	case StableSwap:
		return "stable"
	default:
		return "unknown"
	}
}

// Pool represents a liquidity pool in a DEX.
type Pool struct {
	ID       string
	Token1   string
	Token2   string
	Reserve1 float64
	Reserve2 float64
	Type     PoolType
}

// AmountOut calculates the output amount given an input token and amount.
// Returns the output amount, output token, and any error.
func (p *Pool) AmountOut(tokenIn string, amountIn float64) (float64, string, error) {
	if amountIn <= 0 {
		return 0, "", errors.New("amount in must be positive")
	}

	var reserveIn, reserveOut float64
	var tokenOut string

	switch tokenIn {
	case p.Token1:
		reserveIn = p.Reserve1
		reserveOut = p.Reserve2
		tokenOut = p.Token2
	case p.Token2:
		reserveIn = p.Reserve2
		reserveOut = p.Reserve1
		tokenOut = p.Token1
	default:
		return 0, "", fmt.Errorf("token %s not found in pool %s", tokenIn, p.ID)
	}

	var out float64
	switch p.Type {
	case ConstantProduct:
		out = constantProductOut(reserveIn, reserveOut, amountIn)
	case StableSwap:
		out = stableSwapOut(reserveIn, reserveOut, amountIn)
	default:
		return 0, "", fmt.Errorf("unknown pool type: %d", p.Type)
	}

	return out, tokenOut, nil
}

// OtherToken returns the other token in the pool given one token.
func (p *Pool) OtherToken(token string) (string, error) {
	switch token {
	case p.Token1:
		return p.Token2, nil
	case p.Token2:
		return p.Token1, nil
	default:
		return "", fmt.Errorf("token %s not found in pool %s", token, p.ID)
	}
}
