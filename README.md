# uniswap-v4-sdk-go

A native Go SDK for Uniswap v4. No Node process, no hand-rolled calldata.

The TypeScript SDK is the reference for how v4 calldata must be built: an
`eth_call`-shaped ABI encoding twice over, once for the router command and once
for the v4 action bundle inside it. A single wrong offset produces a swap that
compiles, ships, and reverts — or worse, settles the wrong delta. This SDK is
port and parity test: every byte it encodes is compared against the TS
implementation in CI.

```
go get github.com/JackCC703/uniswap-v4-sdk-go
```

## Status

Early. Swaps, routes, exact-input quoting and positions work end to end, each
checked against the TS SDK in CI. Exact-output quotes, local swap math and the
decoder are still to come. See [Roadmap](#roadmap).

## What works

| Area | Package | Checked against TS |
|---|---|---|
| Tick ↔ sqrt-ratio math | `mathx` | 14 ticks + 6 inverse cases |
| Sqrt-price / amount deltas | `mathx` | 3 pool shapes × 8 formulas |
| Currency ordering, native ETH | `entities` | 4 pool keys |
| PoolKey, PoolId | `entities` | 4 keccak IDs |
| Hook permission bits | `entities` | 5 hook addresses |
| ABI encoding (tuples, dynamic arrays, signed ints) | `abi` | 5 encodings |
| v4 actions + `abi.encode(bytes,bytes[])` | `planner` | 5 full plans |
| Universal Router command envelope | `router` | 5 envelopes |
| Whole swap request | `BuildSwap` | 1 full calldata (2122 hex chars) |
| Multi-hop route | `BuildRouteSwap` | 2-hop calldata, UR 2.0 and 2.1.1 |
| Exact-output swap and route | `BuildSwapExactOut`, `BuildRouteSwapExactOut` | single + 2-hop calldata, UR 2.0 and 2.1.1 |
| Pool state reads (StateView) | `stateview` | getSlot0, getLiquidity, getProtocolFees, getFeeGrowthGlobals |
| Exact-input quotes (V4Quoter) | `quoter` | single + 2-hop calldata, live mainnet |
| Position amounts with slippage | `entities.Position` | mint and burn amounts, both directions |
| Positions via PositionManager | `positions` | mint/increase/decrease/burn/collect calldata, Permit2 multicall |
| Execution on a mainnet fork | `forktest` | swaps plus a live position mint |

## Usage

A single-pool exact-input swap, from a pool to `execute()` calldata:

```go
pool, err := entities.NewPool(
    entities.Ether, usdc, // currencyA, currencyB — order does not matter
    500, 10,              // fee, tickSpacing
    entities.AddressZero, // hooks
    sqrtRatioX96, liquidity, tickCurrent,
)

mp, plan, err := uniswapv4sdk.BuildSwap(uniswapv4sdk.Swap{
    Pool:         pool,
    ZeroForOne:   true,
    AmountIn:     big.NewInt(1e15),
    AmountOutMin: big.NewInt(2_000_000),
})
// mp.Calldata -> Universal Router execute(bytes,bytes[])
// mp.Value    -> msg.value to send
```

The transaction sender is both payer and recipient: `SETTLE_ALL` pulls the input
from it through Permit2, and `TAKE_ALL` pays the output back to it. There is no
recipient parameter to set, in this SDK or in the v4 action itself — send from
the address that should receive the output.

A two-hop route, USDC → DAI → USDT, is the same call with the pools in order:

```go
mp, plan, err := uniswapv4sdk.BuildRouteSwap(uniswapv4sdk.Route{
    Pools:        []*entities.Pool{usdcDai, daiUsdt},
    Input:        usdc,
    AmountIn:     big.NewInt(100_000_000),
    AmountOutMin: big.NewInt(0),
})
```

The pools must chain — each one's far side is the next one's input — and
`BuildRouteSwap` rejects a route where they do not. There is no direction flag:
the router derives each hop's direction from the currencies in the path. Each
`PathKey` carries the currency that hop produces, the pool's fee, tick spacing
and hooks, and empty hook data.

Exact output fixes the amount received and bounds what may be paid for it:

```go
mp, plan, err := uniswapv4sdk.BuildSwapExactOut(uniswapv4sdk.SwapExactOut{
    Pool:            pool,
    ZeroForOne:      true,
    AmountOut:       big.NewInt(63_100_000_000_000_000), // exact WETH out
    AmountInMaximum: big.NewInt(110_000_000),            // at most 110 USDC in
})
```

`BuildRouteSwapExactOut` is the multi-hop equivalent. Its path is not the
input's path reversed field for field: the reference's
`encodeRouteToPath(route, true)` names each pool's **input** currency, while an
exact-input path names each pool's output. The settle amount is the maximum,
since the exact input is only known once the swap executes.

Building the action bundle by hand, for anything the one-call helper does not
cover:

```go
p := planner.NewPlan(planner.V2_0)
p.AddSwapExactInSingle(planner.SwapExactInSingleParams{ /* ... */ })
p.AddSettleAll(usdcAddr, amountIn)
p.AddTakeAll(wethAddr, big.NewInt(0))

rp := router.NewRoutePlanner()
rp.AddV4Swap(p)
mp, err := rp.Execute(nil)      // nil deadline -> execute(bytes,bytes[])
mp, err = rp.Execute(deadline)  //          -> execute(bytes,bytes[],uint256)
```

Routing details worth knowing:

- Native ETH sorts before every token, and is encoded as the zero address.
- `AddSettle`/`AddTake` with a nil amount encode `0`, the "full open delta"
  sentinel — not "zero amount".
- Universal Router 2.1.1 and later add `minHopPriceX36` to the swap structs.
  `planner.Version` / `Swap.RouterVersion` selects the ABI; the default `2.0`
  matches routers deployed before that change. On a route the field is one
  price limit per pool (`Route.MinHopPriceX36`), and it is only encoded from
  2.1.1 on.
- A V4_SWAP command input is the finalized v4 plan itself, not an ABI-wrapped
  one. `RoutePlanner.AddV4Swap` does this for you.

## Quoting

Two reads cover a quote, and they answer different questions.

`stateview` reads what the PoolManager already stores for a PoolId: price, tick,
fees, in-range liquidity, protocol fees and fee growth. That is the state a
local swap calculation needs, and it is also what you load a pool from when you
do not want to carry a snapshot:

```go
sc := stateview.NewClient("https://eth.llamarpc.com")
pool, err := sc.LoadPool(ctx, usdc, weth, 500, 10, entities.AddressZero)
slot, err := sc.Slot0(ctx, poolID)
```

`LoadPool` sorts the currencies, builds the PoolKey, reads slot0 and liquidity
and returns an `entities.Pool`. The two reads happen at the RPC's latest block
taken separately; call `Slot0` and `Liquidity` yourself when both must come
from the same block.

`quoter` asks the deployed V4Quoter, which simulates the swap inside a
PoolManager lock and returns the output amount and a gas estimate:

```go
qc := quoter.NewClient("https://eth.llamarpc.com")
q, err := qc.QuoteExactInSingle(ctx, pool.Key(), true, big.NewInt(100_000_000), nil)

path := []planner.PathKey{
	{IntermediateCurrency: daiAddr, Fee: 100, TickSpacing: 1, Hooks: entities.AddressZero},
	{IntermediateCurrency: usdtAddr, Fee: 3000, TickSpacing: 60, Hooks: entities.AddressZero},
}
q, err = qc.QuoteExactIn(ctx, usdc, path, big.NewInt(100_000_000))
```

`quoteExactInput` is not `view` — it executes the swap and reverts the state
afterwards — but `eth_call` discards that state, so no transaction is sent and
no funds are needed. The quote is only as good as the block it runs at; pin a
block on your node when you need a reproducible one.

## Positions

`entities.Position` holds liquidity in a tick range and derives its token
amounts. Slippage works in opposite directions on entry and exit, as v4 does:
a mint is bounded by maximum amounts (amount1 grows when the price slips up,
amount0 when it slips down), while a decrease or burn asks for minimum amounts.

`positions` encodes the PositionManager call for each action:

```go
pos, err := entities.NewPosition(pool, tickLower, tickUpper, liquidity)
call, err := positions.BuildMint(positions.MintParams{
	Position:  pos,
	Recipient: owner,
	Slippage:  big.NewRat(5, 1000), // 0.5%
	Deadline:  big.NewInt(deadline),
})
// call.Calldata is modifyLiquidities(bytes,uint256) or multicall(bytes[]).
```

- `BuildMint` emits `MINT_POSITION` and `SETTLE_PAIR`; for a native pool it
  adds `SWEEP` and returns the ETH value to send. Set
  `CreatePoolSqrtPriceX96` to prepend `initializePool`.
- `BuildIncrease` emits `INCREASE_LIQUIDITY` and `CLOSE_CURRENCY` twice — not
  `SETTLE_PAIR` — because accrued fees can flip one side's delta positive.
- `BuildDecrease` and `BuildBurn` emit `DECREASE_LIQUIDITY` / `BURN_POSITION`
  followed by `TAKE_PAIR` to the caller.
- `BuildCollect` emits a zero `DECREASE_LIQUIDITY` and `TAKE_PAIR` to collect
  fees without removing liquidity.
- Set `Permit` with `BuildMint` / `BuildIncrease` to include a Permit2
  `permitBatch` in the same call; the builders then return the
  `multicall(bytes[])` envelope.

The builders produce calldata only: signing, Permit2 signatures and sending
stay with the caller.

## Correctness

`testdata/vectors.json` is generated by the TypeScript SDKs, never by this
package. `vectors/` decodes each recorded plan and re-encodes it with the Go
encoder, then compares the result byte for byte — so both the per-action
parameter encoding and the outer `(bytes, bytes[])` layout are covered.

`testdata/route_calldata.json` covers a two-hop `SWAP_EXACT_IN` route the same
way, under both router ABIs. Its `path` is a dynamic array of dynamic structs,
so it exercises the nested head layout a single swap does not.

`testdata/exact_out_calldata.json` does the same for exact output: a
single-pool `SWAP_EXACT_OUT_SINGLE` and the same two-hop route as
`SWAP_EXACT_OUT`, under both ABIs. Besides checking the swap struct and the
`minHopPriceX36` placement (a scalar for single, an array for a route), it pins
the path semantics — exact output names each hop's input currency — and the
bounded `SETTLE_ALL` amount.

`testdata/exact_out_route3.json` pushes that to three hops through pools with
different fee, tick spacing and hooks, where a wrong path direction can no
longer still come out valid. It also records the decoded action list, so the
settle amount (`amountInMaximum`, on the input) and the take amount (`0`, the
full-open-delta sentinel, on the output) can be read without decoding the
plan.

`quoter/testdata/` holds ethers-encoded calldata for a 100 USDC single-pool
quote and the USDC→DAI→USDT path, which were then executed against the mainnet
V4Quoter to confirm the encoding is what the deployed contract expects. The Go
encoder has to reproduce both byte strings; the canned
return data then checks the `(amountOut, gasEstimate)` decode. The live tests
(`TestMainnetStateView`, `TestMainnetV4Quoter`) read the deployed contracts and
skip unless `FORK_RPC_URL` is set.

`testdata/position_calldata.json` is the same idea for positions: mint,
increase, decrease, burn and collect, plus the Permit2 and initializePool
variants that switch the output to `multicall`. It records the reference
amounts as well, so a mismatch shows whether the position math or the encoding
moved. Regenerate it with `./scripts/genpositions.sh`.

`testdata/swap_calldata.json` closes a gap those vectors cannot: replaying
recorded parameters through the encoder only proves the two agree, not that the
reference is right about the layout. It holds the calldata the TS SDKs produce
for a whole swap — pool key, plan, `V4_SWAP` and the `execute()` envelope — and
`BuildSwap` has to reproduce it from scratch. That is what catches a head-size
mistake, such as a static tuple counted as one word instead of one per member.

Regenerate after a dependency bump:

```sh
./scripts/genvectors.sh
./scripts/gencalldata.sh
./scripts/genpositions.sh
```

Review the diff before committing it: the fixtures are only useful if they are
actually reference output. Each script pins its SDK versions; change the
pins deliberately, in the same commit as the fixture they regenerate.

```sh
go test ./...
```

## Execution

Encoding parity still assumes the reference is right about the *semantics* of
what it encodes. `forktest/` removes that assumption: it starts `anvil` against
an Ethereum mainnet RPC, impersonates an existing USDC holder, funds gas, and
submits the calldata this SDK produced to the real Universal Router and
PoolManager. Two swaps run: an exact-input swap (`TestForkSwap`, which asserts
the exact input and a nonzero output) and an exact-output swap
(`TestForkSwapExactOut`, which asserts the exact output and an input within the
maximum). `TestForkMintPosition` mints a single-sided position through the
deployed PositionManager and checks that the NFT appears and the spend stays
inside the slippage cap.

```sh
FORK_RPC_URL=https://eth.drpc.org go test ./forktest -v
```

It skips unless `FORK_RPC_URL` is set, and needs `anvil` on `PATH`. No key or
funds are involved: the fork is local and throwaway. The RPC has to serve
archive-free `anvil` state and the standard anvil methods; providers that gate
`anvil_setBalance` behind a token will not work.

The test runs at whatever block the RPC returns, so a sudden revert usually
means mainnet moved rather than that the encoding broke. The pool and holder
addresses in the test are mainnet constants and need updating if that happens.

## Roadmap

- [x] M1 core: math, currencies, pool keys/ids, hook permissions, ABI encoder
- [x] M2 calldata: v4 actions, planner, Universal Router envelope, vectors
- [x] Quoting: `StateView` pool-state reads, V4Quoter exact-input quotes
      (single pool and path)
- [ ] Quoting: exact-output quotes, local swap math from `StateView` state
- [x] Positions: `MINT_POSITION`, `INCREASE_LIQUIDITY`, `DECREASE_LIQUIDITY`,
      `BURN_POSITION`, collect, and Permit2 batch permits via PositionManager
- [x] `SWAP_EXACT_IN` multi-hop route encoding (`BuildRouteSwap`, UR 2.0/2.1.1)
- [x] `SWAP_EXACT_OUT` / multi-hop exact-output encoding
- [ ] Decoder: parse an existing execute() payload back into a plan

## License

MIT
