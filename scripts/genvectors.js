// Command genvectors produces the differential fixtures the Go tests check
// against. It must be run from a checkout of Uniswap/sdks that has the
// TypeScript SDKs installed; the output is committed to testdata/.
//
// Every value here is produced by the reference implementation, never by the
// Go port, so a Go test failing against these fixtures means the port diverged.
const { CurrencyAmount, Ether, Percent, Token, TradeType } = require('@uniswap/sdk-core')
const { Actions, Pool, Route, Trade, V4Planner, Hook, V4PositionPlanner, URVersion } = require('@uniswap/v4-sdk')
const { encodeSqrtRatioX96, TickMath, SqrtPriceMath, nearestUsableTick } = require('@uniswap/v3-sdk')
const { CommandType, RoutePlanner } = require('@uniswap/universal-router-sdk')
const { defaultAbiCoder } = require('ethers/lib/utils')
const JSBI = require('jsbi')
const fs = require('fs')
const path = require('path')

const WETH = new Token(1, '0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2', 18, 'WETH', 'Wrapped Ether')
const USDC = new Token(1, '0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48', 6, 'USDC', 'USD Coin')
const DAI  = new Token(1, '0x6B175474E89094C44Da98b954EedeAC495271d0F', 18, 'DAI', 'Dai Stablecoin')

const out = {}

// --- Tick math -------------------------------------------------------------
const ticks = [-887272, -887271, -200000, -100, -1, 0, 1, 2, 100, 1000, 250000, 500000, 887271, 887272]
out.tickMath = ticks.map((tick) => ({
  tick,
  sqrtRatioX96: TickMath.getSqrtRatioAtTick(tick).toString(),
}))

// These stay JSBI: v3-sdk's getTickAtSqrtRatio compares its argument against
// MAX_SQRT_RATIO without converting it first, so a decimal string fails the
// invariant and the call throws for every input. Stringify only the output.
const ratios = [
  TickMath.MIN_SQRT_RATIO,
  TickMath.getSqrtRatioAtTick(-500000),
  TickMath.getSqrtRatioAtTick(-1),
  encodeSqrtRatioX96(1, 1),
  TickMath.getSqrtRatioAtTick(1),
  TickMath.getSqrtRatioAtTick(400000),
]
out.tickAtSqrtRatio = ratios.map((r) => ({
  sqrtRatioX96: r.toString(),
  tick: TickMath.getTickAtSqrtRatio(r),
}))

// --- SqrtPriceMath ---------------------------------------------------------
// SqrtPriceMath left-shifts these without converting, so they have to be JSBI
// already. Strings throw "x.__digit is not a function", not a clean error.
const liquidity = JSBI.BigInt('1000000000000000000') // 1e18
const amountIn = JSBI.BigInt('1000000')
out.sqrtPrice = []
const sqrtPairs = [
  [encodeSqrtRatioX96(1, 1), encodeSqrtRatioX96(2, 1)],
  [TickMath.getSqrtRatioAtTick(-1000), TickMath.getSqrtRatioAtTick(1000)],
  [JSBI.BigInt('79228162514264337593543950336'), JSBI.BigInt('7922816251426433759354395033')],
]
for (const [a, b] of sqrtPairs) {
  out.sqrtPrice.push({
    sqrtRatioAX96: a.toString(),
    sqrtRatioBX96: b.toString(),
    liquidity: liquidity.toString(),
    amount0Up: SqrtPriceMath.getAmount0Delta(a, b, liquidity, true).toString(),
    amount0Down: SqrtPriceMath.getAmount0Delta(a, b, liquidity, false).toString(),
    amount1Up: SqrtPriceMath.getAmount1Delta(a, b, liquidity, true).toString(),
    amount1Down: SqrtPriceMath.getAmount1Delta(a, b, liquidity, false).toString(),
    nextFromInput0: SqrtPriceMath.getNextSqrtPriceFromInput(a, liquidity, amountIn, true).toString(),
    nextFromInput1: SqrtPriceMath.getNextSqrtPriceFromInput(a, liquidity, amountIn, false).toString(),
    nextFromOutput0: SqrtPriceMath.getNextSqrtPriceFromOutput(a, liquidity, amountIn, true).toString(),
    nextFromOutput1: SqrtPriceMath.getNextSqrtPriceFromOutput(a, liquidity, amountIn, false).toString(),
  })
}

// --- Pool keys, pool IDs ---------------------------------------------------
const keyCases = [
  { a: Ether.onChain(1), b: USDC, fee: 500, tickSpacing: 10, hooks: '0x0000000000000000000000000000000000000000' },
  { a: USDC, b: WETH, fee: 3000, tickSpacing: 60, hooks: '0x0000000000000000000000000000000000000000' },
  { a: WETH, b: USDC, fee: 100, tickSpacing: 1, hooks: '0x0000000000000000000000000000000000000abc' },
  { a: DAI, b: USDC, fee: 0x800000, tickSpacing: 4, hooks: '0x00000000000000000000000000000000000f3c00' },
]
out.poolKeys = keyCases.map(({ a, b, fee, tickSpacing, hooks }) => ({
  currencyA: a.isNative ? 'NATIVE' : a.address,
  currencyB: b.isNative ? 'NATIVE' : b.address,
  key: Pool.getPoolKey(a, b, fee, tickSpacing, hooks),
  poolId: Pool.getPoolId(a, b, fee, tickSpacing, hooks),
}))

// --- Hook permissions ------------------------------------------------------
const hookAddrs = [
  '0x0000000000000000000000000000000000000000',
  '0x0000000000000000000000000000000000000800',
  '0x0000000000000000000000000000000000003fff',
  '0x0000000000000000000000000000000000000c80',
  '0x00000000000000000000000000000000000f3c00',
]
out.hooks = hookAddrs.map((address) => ({ address, permissions: Hook.permissions(address) }))

// --- v4 planner ------------------------------------------------------------
const sqrtPriceX96 = encodeSqrtRatioX96(1, 1).toString()
const poolNativeUsdc = new Pool(Ether.onChain(1), USDC, 500, 10, '0x0000000000000000000000000000000000000000', sqrtPriceX96, '1000000000000000000', 0)
const poolUsdcWeth = new Pool(USDC, WETH, 3000, 60, '0x0000000000000000000000000000000000000000', sqrtPriceX96, '1000000000000000000', 0)
const poolDaiWeth = new Pool(DAI, WETH, 500, 10, '0x0000000000000000000000000000000000000000', sqrtPriceX96, '1000000000000000000', 0)
const poolWithHook = new Pool(USDC, WETH, 500, 10, '0x0000000000000000000000000000000000000c80', sqrtPriceX96, '1000000000000000000', 0)

function planToJSON(planner) {
  return {
    actions: planner.actions,
    params: planner.params.map((p) => (typeof p === 'string' ? p : p)),
    finalize: planner.finalize(),
  }
}

const plans = []

// single-pool exact-in, native in
{
  const amountIn = CurrencyAmount.fromRawAmount(Ether.onChain(1), '1000000000000000')
  const trade = Trade.createUncheckedTrade({
    route: new Route([poolNativeUsdc], Ether.onChain(1), USDC),
    inputAmount: amountIn,
    outputAmount: CurrencyAmount.fromRawAmount(USDC, '2000000'),
    tradeType: TradeType.EXACT_INPUT,
  })
  const planner = new V4Planner()
  planner.addTrade(trade, new Percent(5, 1000))
  planner.addSettle(trade.route.pathInput, true)
  planner.addTake(poolNativeUsdc.currency1, '0x0000000000000000000000000000000000000002')
  plans.push({ name: 'exact-in-single-native', ur: '2.0', ...planToJSON(planner) })
}

// two-hop exact-in through USDC -> WETH -> DAI, token in
{
  const route = new Route([poolUsdcWeth, poolDaiWeth], USDC, DAI)
  const amountIn = CurrencyAmount.fromRawAmount(USDC, '5000000')
  const trade = Trade.createUncheckedTrade({
    route,
    inputAmount: amountIn,
    outputAmount: CurrencyAmount.fromRawAmount(DAI, '4900000000000000000'),
    tradeType: TradeType.EXACT_INPUT,
  })
  const planner = new V4Planner()
  planner.addTrade(trade, new Percent(1, 100))
  planner.addSettle(route.pathInput, true)
  planner.addTake(route.pathOutput, '0x0000000000000000000000000000000000000002')
  plans.push({ name: 'exact-in-two-hop', ur: '2.0', ...planToJSON(planner) })
}

// exact-out single
{
  const route = new Route([poolUsdcWeth], USDC, WETH)
  const trade = Trade.createUncheckedTrade({
    route,
    inputAmount: CurrencyAmount.fromRawAmount(USDC, '3000000'),
    outputAmount: CurrencyAmount.fromRawAmount(WETH, '1000000000000000'),
    tradeType: TradeType.EXACT_OUTPUT,
  })
  const planner = new V4Planner()
  planner.addTrade(trade, new Percent(5, 1000))
  planner.addSettle(route.pathInput, true)
  planner.addTake(route.pathOutput, '0x0000000000000000000000000000000000000002')
  plans.push({ name: 'exact-out-single', ur: '2.0', ...planToJSON(planner) })
}

// hook pool with hookData + dynamic fee flag
{
  const amountIn = CurrencyAmount.fromRawAmount(USDC, '1000000')
  const trade = Trade.createUncheckedTrade({
    route: new Route([poolWithHook], USDC, WETH),
    inputAmount: amountIn,
    outputAmount: CurrencyAmount.fromRawAmount(WETH, '400000000000000'),
    tradeType: TradeType.EXACT_INPUT,
  })
  const planner = new V4Planner()
  planner.addTrade(trade, new Percent(1, 100))
  // addSettlePair existed only in older v4-sdk releases; SETTLE_PAIR by hand
  // produces the same action and params.
  planner.addAction(Actions.SETTLE_PAIR, [USDC.address, WETH.address])
  plans.push({ name: 'hook-pool-settle-pair', ur: '2.0', ...planToJSON(planner) })
}

// UR 2.1.1 variant: swap structs gain minHopPriceX36
{
  const route = new Route([poolUsdcWeth], USDC, WETH)
  const trade = Trade.createUncheckedTrade({
    route,
    inputAmount: CurrencyAmount.fromRawAmount(USDC, '1000000'),
    outputAmount: CurrencyAmount.fromRawAmount(WETH, '400000000000000'),
    tradeType: TradeType.EXACT_INPUT,
  })
  const planner = new V4Planner()
  planner.addTrade(trade, new Percent(1, 100), ['123456789012345678901234567890123456'], URVersion.V2_1_1)
  planner.addSettle(route.pathInput, true, undefined, URVersion.V2_1_1)
  plans.push({ name: 'exact-in-single-ur211', ur: '2.1.1', ...planToJSON(planner) })
}

out.plans = plans

// --- Universal Router envelope --------------------------------------------
const routerCases = []
for (const plan of plans) {
  const planner = new V4Planner()
  // rebuild from the recorded actions/params so the router sees the same bytes
  const [actions, params] = defaultAbiCoder.decode(['bytes', 'bytes[]'], plan.finalize)
  for (let i = 0; i < params.length; i++) {
    const action = parseInt(actions.slice(2 + i * 2, 4 + i * 2), 16)
    planner.actions = planner.actions.concat(action.toString(16).padStart(2, '0'))
    planner.params.push(params[i])
  }
  const rp = new RoutePlanner()
  rp.addCommand(CommandType.V4_SWAP, [planner.finalize()])
  routerCases.push({
    plan: plan.name,
    commands: rp.commands,
    inputs: rp.inputs,
  })
}
out.router = routerCases

// --- ABI encoder -----------------------------------------------------------
const abiTypes = [
  ['address', 'uint256', 'bool'],
  ['bytes', 'bytes[]'],
  ['(address currency0,address currency1,uint24 fee,int24 tickSpacing,address hooks) key'],
  ['int24'],
  ['uint128'],
]
out.abi = abiTypes.map((types, i) => {
  const valuesByIndex = [
    ['0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48', '1000000', true],
    ['0x060c0f', ['0x01', '0x0000']],
    [['0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48', '0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2', 500, -10, '0x0000000000000000000000000000000000000c80']],
    [-887272],
    ['340282366920938463463374607431768211455'],
  ]
  return {
    types,
    values: valuesByIndex[i].map((v) => (typeof v === 'object' && !Array.isArray(v) ? v : v)),
    encoded: defaultAbiCoder.encode(types, valuesByIndex[i]),
  }
})

// Next to the script, so genvectors.sh can copy it out of its scratch dir and
// running it in place also works.
const dir = path.join(__dirname, 'testdata')
fs.mkdirSync(dir, { recursive: true })
fs.writeFileSync(path.join(dir, 'vectors.json'), JSON.stringify(out, null, 2))
console.log('wrote', path.join(dir, 'vectors.json'))
console.log('plans', plans.length, 'router', routerCases.length)
