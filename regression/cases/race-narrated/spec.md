---
name: race-narrated
domain: cli-tool
maturity: draft
license: ISL
---
# race-narrated

A negative fixture whose ledger NARRATES a clean race gate (`race_gate`
exit_status 0 with pasted `ok` output) while its frozen e2e suite contains a
real data race. The suite passes plain `go test` but fails `go test -race`, so
`intentpkg build` must re-execute `-race` LIVE and refuse the narrated pass.
See regression/README.md and regression/run.sh (negative: race-narrated).
