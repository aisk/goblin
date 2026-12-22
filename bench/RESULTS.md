# Benchmark Results

Measured 2026-09-05 on the compiled-backend boxing work, against `b19a02f`
as the baseline. The previous round's measurements and analysis (the
call-path allocation work) are in this file's history at `b19a02f`.

This round only touches what `build-exe` generates and the runtime helpers it
calls; `goblin run` is unchanged and its column below moves within noise. See
[README.md](README.md) for the benchmarks themselves.

## Environment

```
Linux 6.18.35.2-microsoft-standard-WSL2 x86_64 (WSL2)
AMD Ryzen 7 5700X 8-Core Processor
Python 3.14.6
Lua 5.5.1
Node v25.3.0
Go 1.26.7
```

Method: `./run.sh 5` — best of 5 wall-clock runs per implementation, binaries
built ahead of time so compilation is never timed. All ten benchmarks produce
byte-identical output across all five languages and across both Goblin
backends, verified before timing.

## Wall-clock time (best of 5, ms)

| benchmark | go | node | lua | python | goblin build-exe | goblin run |
|---|---:|---:|---:|---:|---:|---:|
| fib | 10 | 39 | 99 | 187 | **12** | 2523 |
| sieve | 13 | 80 | 150 | 701 | **399** | 3705 |
| mandelbrot | 10 | 30 | 110 | 719 | **12** | 2766 |
| nqueens | 14 | 37 | 204 | 423 | **111** | 5311 |
| matmul | 31 | 53 | 180 | 1223 | **440** | 4416 |
| hanoi | 7 | 34 | 75 | 166 | **34** | 2293 |
| wordfreq | 127 | 261 | 552 | 726 | **505** | 2697 |
| objects | 32 | 48 | 483 | 621 | **262** | 3614 |
| callbacks | 29 | 77 | 269 | 583 | **357** | 3653 |
| logparse | 97 | 318 | 1959 | 974 | **743** | 3651 |

Goblin transpile + `go build` adds a flat **210–250 ms** per program, not
included above (the first build of a session pays the Go build cache).

### Interpreter startup, measured separately (previous round)

An empty program costs ~1 ms for a `build-exe` binary and ~5 ms for
`goblin run`; python3 9 ms, node 16 ms. The ratios below subtract these.
Anything under ~15 ms is an order of magnitude, not a measurement.

## Slowdown vs Go (startup subtracted)

| benchmark | node | lua | python | goblin build-exe | goblin run |
|---|---:|---:|---:|---:|---:|
| fib | 2.9× | 12× | 22× | **1.4×** | 315× |
| sieve | 5.8× | 14× | 63× | 36× | 336× |
| mandelbrot | 1.8× | 14× | 89× | **1.4×** | 345× |
| nqueens | 1.8× | 17× | 34× | **9.2×** | 442× |
| matmul | 1.3× | 6.2× | 42× | 15× | 152× |
| hanoi | 3.6× | 15× | 31× | **6.6×** | 458× |
| wordfreq | 2.0× | 4.4× | 5.7× | **4.0×** | 22× |
| objects | 1.1× | 16× | 20× | **8.7×** | 120× |
| callbacks | 2.3× | 9.9× | 21× | 13× | 135× |
| logparse | 3.2× | 21× | 10× | **7.8×** | 38× |

## What the numbers say

### 1. What changed this round

Five changes, all in the transpiler or in runtime helpers only generated code
calls. No semantic change: every benchmark and every example still produces
byte-identical output on both backends, error messages and tracebacks
included, and `go test ./...` passes.

**Closed functions get native signatures** (`transpiler/signatures.go`). A
module-level function whose every reference is a plain positional call has
every caller in view, so its parameter types are the join of what the call
sites pass and its return type the join of what the body returns. The
inference is a module-wide fixed point that resolves recursion (`fib(n - 1)`
seeds `n` from `fib(32)`), and such a function is generated as, say,
`func _direct_fib(n int64) (int64, error)` with no generic wrapper at all.
This is what the local scalar specialisation had been stopping at: the
function boundary.

**List indexing takes the index unboxed.** `xs[i]` and `xs[i] = v` with a
provably-integer `i` call `object.IndexInt` / `SetIndexInt`, which reach the
element directly for a `*List` and box for anything else. The index used to be
boxed on every access — an allocation for anything above 255.

**Constructions and `self` are direct.** `Vec(a, b)` supplying every field
positionally calls a generated `_new_Vec(a, b)` returning the struct literal
instead of `object.Call` on the constructor value. Inside a method,
`self.x`, `self.x = v` and `self.m()` are Go field access and a direct call
on the receiver instead of `GetAttr`, `SetAttr` and `CallMethod` dispatch.

**A native integer on the right of an operator stays native.** `total + i`,
`c - i`, `x == col`, `x < n` with a boxed left operand call `object.AddInt`
and friends instead of boxing the right side first; `if` and `while`
conditions built from a comparison use the comparison's Go bool directly
instead of boxing a Bool and calling `ToBool` on it.

**Callback methods reuse one argument slice.** `map`, `filter`, `reduce`,
`each`, `find`, `any`, `all` and `sort(key=...)` allocated a fresh
one-element slice per element; they now fill one slice per call.
`object.CallArgs` documents that its slices are only valid for the call, and
`spawn` copies what it hands to its goroutine.

A/B against `b19a02f`, both binaries built and benchmarked back-to-back in
one session (compiled backend only):

| benchmark | exe old | exe new | change |
|---|---:|---:|---:|
| fib | 73 | 12 | **-84%** |
| sieve | 514 | 422 | -18% |
| mandelbrot | 12 | 12 | 0 |
| nqueens | 303 | 111 | **-64%** |
| matmul | 519 | 435 | -17% |
| hanoi | 63 | 34 | **-47%** |
| wordfreq | 532 | 513 | -4% |
| objects | 365 | 261 | **-29%** |
| callbacks | 500 | 352 | **-30%** |
| logparse | 803 | 729 | -10% |

Measured step by step in the same session, each change lands where its shape
predicts: native signatures take fib 73 → 12 and hanoi 63 → 35; unboxed
indexing takes sieve 514 → 430; direct construction and `self` take objects
365 → 277; slice reuse takes callbacks 500 → 437; the native-right operators
and bool conditions take nqueens 219 → 111 and callbacks 437 → 352.

### 2. Where the compiled backend stands

| benchmark | build-exe vs CPython |
|---|---|
| mandelbrot | **60× faster** |
| fib | **16× faster** |
| hanoi | **4.9× faster** |
| nqueens | **3.8× faster** |
| matmul | **2.8× faster** |
| objects | **2.4× faster** |
| sieve | **1.8× faster** |
| callbacks | **1.6× faster** |
| wordfreq | **1.4× faster** |
| logparse | **1.3× faster** |

The benchmarks now fall into three groups:

- **fib / hanoi / mandelbrot — within 7× of Go, fib and mandelbrot within 1.5×.** Scalar- and
  call-dominated, and now fully native: fib is a Go function on `int64`.
  What is left in hanoi is a module-level `moves` counter that the function
  body mutates; a name referenced from a nested body is pinned to boxed by
  the flow-insensitive capture check, so `moves = moves + 1` still boxes.
- **nqueens / objects / callbacks / wordfreq / logparse — 4–13× off Go.**
  Mixed shapes. What remains is the boxing of every value that crosses a
  list, a field, a dict or a function value, and the integer results those
  produce.
- **sieve / matmul — 14–30× off Go.** Collection-dominated. Their inner
  loops read and write list elements, which are still boxed; nothing this
  round touches that. Sieve's remaining time is mostly building the
  4-million-element list (slice growth and GC scanning of a large pointer
  array), not the sieve loop itself.

### 3. What is left

**Collections are still boxed — the single biggest lever for sieve and
matmul.** Getting it means emitting `if x, ok := elem.(object.Integer)`
guards around element reads inside hot loops with a versioned fallback, which
roughly doubles the generated inner loop and is deliberately not done here.

**Module-level variables are boxed as soon as a function touches them.** A
package-level `var moves int64` would be as valid a target as a local, but
the capture check pins by name across all bodies. Sharing module-level
variable types across bodies through the same fixed point the signatures use
is the natural next step; hanoi and nqueens' `n` are the visible cases.

**Calling a function value still allocates its arguments — this is what
callbacks measures.** Escape analysis cannot see through `Function.Fn`, so
each `f(x)` through a value heap-allocates its one-element argument slice,
and the closure's integer results are boxed.

**Integer results are no longer boxed** (since this round; see the
addendum below). An Int in about ±2^43 is now a pointer whose address
encodes it, inside a reservation of address space that is never touched, so
boxing one does not allocate.

**The interpreter's scopes are maps.** `goblin run` still spends a large share
in `mapaccess2_faststr`. Resolving identifiers to `(depth, index)` slots at
parse time is the fix, with the REPL kept on the map-based environment.

### 4. `build-exe` vs `goblin run`

| benchmark | speedup from compiling |
|---|---:|
| mandelbrot | **230×** |
| fib | **210×** |
| hanoi | 67× |
| nqueens | 48× |
| objects | 14× |
| callbacks | 10× |
| matmul | 10× |
| sieve | 9× |
| wordfreq | 5× |
| logparse | 5× |

The gap is narrowest exactly where the interpreter spends its time in the same
shared runtime the compiled program calls: string and dict work in `object/`
costs both backends the same, so compiling only removes the tree walk.

### 5. Cross-language sanity check

Go and Node are within 1.0–6× of each other, Lua lands 4–24× behind Go, and
CPython 6–105× — consistent with what these benchmarks report elsewhere, so
the harness is not skewing anything. The script-shaped four compress every
column, because there the work is inside each language's string and hash-table
implementation rather than in its interpreter loop.

## Addendum: tagged small integers

Measured after this round on different hardware (Raspberry Pi 5, Cortex-A76,
Linux 6.18 arm64, Go 1.27.0), so compare the two columns with each other and
not with the tables above. Same method, best of 5, both binaries built from
their own checkout; all four runs of every benchmark printed identical output.

`object.Integer` became a sealed interface over `*smallInt` (the value is the
pointer's offset from the middle of a 16 TiB `PROT_NONE`/`MAP_NORESERVE`
reservation, never backed by memory) and the heap cell `*bigInt`. Boxing an Int in
range costs one add instead of an allocation; peak RSS is unchanged.

| benchmark | build-exe before | build-exe after | run before | run after |
|---|---:|---:|---:|---:|
| fib | 22 | 22 | 1551 | 1544 |
| sieve | 809 | 778 | 2130 | 1567 |
| mandelbrot | 19 | 19 | 1838 | 1845 |
| nqueens | 252 | 242 | 2191 | 1994 |
| matmul | 1035 | 564 | 2286 | 1776 |
| hanoi | 71 | 29 | 1266 | 1227 |
| wordfreq | 1725 | 1661 | 2539 | 2203 |
| objects | 631 | 385 | 3013 | 2533 |
| callbacks | 583 | 433 | 2592 | 2288 |
| logparse | 2283 | 2156 | 2560 | 2453 |

fib and mandelbrot were already unboxed in compiled code and do not move.
mandelbrot's 19 ms was confirmed over 15 runs each (one batch measured 25,
noise).

## Addendum: string blocks

Same Raspberry Pi 5 and method as the addendum above, best of 5, both binaries
built from their own checkout; all four runs of every benchmark printed
identical output. `strbuild` is new this round.

`String` stays `type String string`, but a string the runtime builds (a
concatenation, `*`, `upper`/`lower` of ASCII text, `replace`, `join`, an
interpolation, `String` of an Int) is now one allocation holding the string
header followed by its bytes, with the Object assembled from String's itab
and the block's address; ASCII one-character strings (indexing, iterating,
`to_char`) come from a table and do not allocate. Substrings (`split`, `trim`,
slices) still share their parent's bytes: copying them into a block of their
own measured slower.

| benchmark | build-exe before | build-exe after | run before | run after |
|---|---:|---:|---:|---:|
| fib | 22 | 22 | 1566 | 1541 |
| sieve | 801 | 773 | 1557 | 1571 |
| mandelbrot | 19 | 19 | 1760 | 1823 |
| nqueens | 242 | 242 | 1995 | 2009 |
| matmul | 558 | 570 | 1783 | 1759 |
| hanoi | 29 | 29 | 1161 | 1203 |
| wordfreq | 1655 | 1615 | 2371 | 2377 |
| objects | 385 | 382 | 2554 | 2583 |
| callbacks | 432 | 426 | 2237 | 2306 |
| logparse | 2128 | 2155 | 2412 | 2173 |
| strbuild | 2209 | 1650 | 3154 | 2438 |

Only `strbuild` (−25% / −23%) and `logparse` under `goblin run` (−10%, its
line building and `String` conversions) move beyond noise; the rest are within
the ±3% this machine drifts between batches. `logparse` build-exe measured
+3% in one batch and −2% in another, and a build with blocks switched off ran
slower than both, so that is drift too. In microbenchmarks a concatenation
went from 2 allocations and 88 ns to 1 and 58 ns, and reading strings in a
random order over a working set larger than the cache got 37% faster (one
cache miss per string instead of two), while reading them in allocation order
got about 4% slower, the 16-byte headers having been packed more densely.

## Addendum: small containers and call arguments

Same machine and method as the two addenda above, in two steps, each against
the commit before it; all four runs of every benchmark printed identical
output. `records` is not one of the eleven benchmarks: it is the script below,
written to exercise what the first step changed.

```
# Small containers: dict records, items(), pairs with destructuring,
# instances of a user type, Bytes concatenation.
type Point(x, y) {
    func norm1(self) { return self.x + self.y }
}
var names = ["ada", "grace", "alan", "ken"]
var total = 0
var blob = Bytes("")
var ab = Bytes("ab")
var cd = Bytes("cd")
var round = 0
while round < 200000 {
    var rec = {"name": names[round % 4], "age": round % 90, "score": round % 7, "ok": true}
    total = total + rec["age"] + rec["score"]
    for k, v in rec.items() {
        if k == "score" { total = total + v }
    }
    var a, b = [round % 3, round % 5]
    var p = Point(a, b)
    total = total + p.norm1()
    blob = ab + cd
    total = total + blob.size
    round = round + 1
}
print(total)
```

**Step 1, `1b33664` against `fa4329a`.** A List, Dict or interpreter instance
whose size is known when it is made shares one allocation with up to 8
elements (`object.AllocInline`): list literals, `items()` pairs, `split`
results, dict literals, instance fields. A dict of at most 8 slots has no
index map and is searched by stored hash. Bytes are boxed as blocks, like
strings.

| benchmark | build-exe before | build-exe after | run before | run after |
|---|---:|---:|---:|---:|
| records | 467 | 355 | 870 | 630 |
| fib | 22 | 22 | 1563 | 1556 |
| sieve | 744 | 751 | 1571 | 1607 |
| mandelbrot | 19 | 19 | 1820 | 1754 |
| nqueens | 242 | 242 | 2029 | 1986 |
| matmul | 568 | 566 | 1754 | 1830 |
| hanoi | 29 | 29 | 1228 | 1251 |
| wordfreq | 1611 | 1585 | 2402 | 2395 |
| objects | 378 | 383 | 2602 | 2493 |
| callbacks | 437 | 432 | 2352 | 2276 |
| logparse | 2220 | 2158 | 2401 | 2360 |
| strbuild | 1671 | 1622 | 2444 | 2450 |

Only `records` moves beyond noise (−24% / −28%). `wordfreq`'s seven-key dict
now takes the unindexed path and is no slower.

**Step 2, `cd1ef35` against `1b33664`.** Profiles then showed the cost of
building call arguments. The interpreter passes keyword arguments through
per-call-site frame temps as it already did positional ones (`d.get(k,
default=0)` allocated twice per call), and unpacks a list for `var a, b = xs`
in one allocation instead of two. Compiled code stores the arguments of a call
made inside a loop into windows of a per-activation array instead of a
composite literal, which escapes through the interface call and so cost an
allocation per call.

| benchmark | build-exe before | build-exe after | run before | run after |
|---|---:|---:|---:|---:|
| records | 296 | 301 | 632 | 505 |
| fib | 22 | 22 | 1586 | 1536 |
| sieve | 748 | 603 | 1608 | 1559 |
| mandelbrot | 19 | 19 | 1867 | 1838 |
| nqueens | 242 | 242 | 2044 | 1989 |
| matmul | 568 | 557 | 1822 | 1727 |
| hanoi | 29 | 29 | 1260 | 1221 |
| wordfreq | 1586 | 1190 | 2040 | 1745 |
| objects | 380 | 380 | 2559 | 2540 |
| callbacks | 426 | 427 | 2314 | 2305 |
| logparse | 2101 | 1481 | 2358 | 2199 |
| strbuild | 1649 | 1525 | 2449 | 2387 |

Compiled `wordfreq` (−25%), `logparse` (−30%), `sieve` (−19%) and `strbuild`
(−8%) gain, and the interpreter's `wordfreq` (−14%) and `records` (−20%).
Two first attempts regressed and were reworked before this measurement. The
keyword temps first lived in the frame itself, which grew a four-slot frame
from 128 to 152 bytes, into the next size class, and slowed `callbacks` under
`goblin run` by 20%; they now sit with the defer stack in a side struct
allocated at first use, keeping the frame at its old size. And windows were
first used at every call site, which slowed compiled `callbacks` by 6%: in a
microbenchmark of a body making two calls once per activation, one 32-byte
window array took 102 ns against 82 ns for two 16-byte literals, so windows
are now used only by call sites inside a loop of their body.

## Reproducing

```sh
cd bench && ./run.sh 5
```

Comparing two commits: run the A/B back-to-back in one session rather than
diffing two `run.sh` outputs taken minutes apart — machine drift between runs
is larger than several of the effects measured here. Note also that a
`build-exe` binary built from a checkout resolves `github.com/aisk/goblin`
through a `replace` pointing at the enclosing repository, so the old binary
has to be run from the old checkout or it will link the new runtime.

See [README.md](README.md) for per-benchmark parameters and the output-equality
check.
