# AB-REPORT — Opus authors the tests, Haiku writes the code

The cross-model matrix (`trials/XMODEL-MATRIX.md`) ran every non-author cell
*clean-room*: the implementer never saw the tests. This trial runs the **actual
v8 two-LLM division of labor** instead — the keystone-2 design — and inverts the
roles from the earlier kv-xmodel run:

- **LLM-A (test author) = Opus.** Wrote `spec.md` and the **frozen** oracle
  `e2e/counter_test.go` (13 tests incl. a 200-way concurrent-increment test).
  Authentic: Opus is the session model, so it wrote the suite directly.
- **LLM-B (code author) = Haiku.** Given the spec **and the visible frozen
  tests** (the contract), wrote the service and iterated to green — forbidden to
  modify the test file.

This is the adversarial separation v8 is built on: the cheap/fast model satisfies
a rigorous contract it did not write and cannot soften.

## Result — green, first iteration, race-clean

```
go test ./e2e/...        ok   example.com/counterab/e2e
go test -race ./e2e/...  ok   (8/8 across repeated runs, in isolation)
```

Independently verified by Opus after Haiku reported done:
- the frozen oracle is **byte-identical** (`sha1 cd10e9aa…`) — Haiku did not
  touch the tests;
- **stdlib only** — no `require` block, no third-party imports;
- both `go test` and `go test -race` pass; 8/8 on a repeated-race loop.

Haiku took **1 iteration** (one unused-import fix, then green) — notably faster
to converge than the clean-room cells, because the tests were visible: it could
read the exact status codes and shapes instead of inferring them from prose.

## The finding — a precise spec + a visible test closes the gap an ambiguous spec opened

In the earlier *clean-room* `noteapi-haiku` cell, the spec was silent on the
server startup handshake, and Haiku improvised a **close-then-rebind TOCTOU**
(`findFreePort()` opens `:0`, records the port, closes it; `main` re-binds) that
flaked under parallel port contention (2/8 contended).

Here the `counter` spec **explicitly required** "bind the listener once and serve
on that same bound listener — do not probe a port, release it, and re-bind," and
a visible test boots the real binary and drives it. Haiku got it right on the
first try:

```go
listener, _ := net.Listen("tcp", "127.0.0.1:"+port)   // bound ONCE
fmt.Printf("LISTENING %s\n", listener.Addr().String())
http.Serve(listener, nil)                              // served on the same listener
```

8/8 race-clean. Same model, same task family — the difference was the spec
precision and the visible contract. That is the v8 thesis in miniature: the
intent (made precise) carries the behavior, and a weaker model executes it
reliably when the contract is explicit and checkable.

## Honest scope

Same provider family (Anthropic). One spec. Opus authored both the spec and the
oracle, so "Opus tests, Haiku codes" is a within-vendor A/B, not cross-provider.
The visible-tests setup is genuinely easier for the coder than clean-room
(by design — it is how the v8 pipeline actually runs), so this measures
"can a cheap model satisfy a strong model's contract," not "can it infer the
contract from prose" (that is what the clean-room matrix measured).
