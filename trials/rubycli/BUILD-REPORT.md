# rubycli BUILD-REPORT

## Plan

Replace the stub `src/rbkv.rb` with a real implementation satisfying `spec.md`
and the frozen `tests/rbkv_test.rb`. Zero third-party gems; stdlib only.

Key decisions made before writing code:

1. **Atomic writes**: use `File.open` with `O_RDWR|O_CREAT|O_EXCL` directly in
   the store's directory (same filesystem), then `File.rename` — mirrors the
   Tempfile+rename pattern but avoids Ruby's `Tempfile` placing the file in
   `/tmp` which is often a different filesystem on Linux.
2. **JSON parsing/encoding**: hand-rolled flat-object parser and encoder matching
   the same logic as `parse_flat_object` in the frozen test helper. No `require
   "json"` — though that is stdlib too — to keep the implementation fully
   transparent.
3. **Store-on-disk format**: the same compact `{"k":"v",...}` object shape that
   `list` emits, enabling a single codec path.
4. **Clear prompt**: `$stderr.print "clear all pairs? [y/N] "` then `$stderr.flush`
   before `$stdin.gets`. This ensures the prompt appears on stderr (tests check
   `err.strip` is non-empty) without a trailing newline before the user types.

## Compile / test evidence (single pass — no iteration needed)

```
$ ruby -c src/rbkv.rb
Syntax OK

$ ruby -Itests tests/rbkv_test.rb
Run options: --seed 36903

# Running:

............

Finished in 1.732463s, 6.9266 runs/s, 34.6328 assertions/s.

12 runs, 60 assertions, 0 failures, 0 errors, 0 skips
```

## intentpkg build output

```
check rubycli: tests/intent-map.yaml
  - ledger format: new (single-ledger schema)
  - intents: 12; test funcs: 12; oracle pins: 1
  - review verdict: ready
check OK
build gate PASSED for rubycli
exit=0
```

## Uncertainties for skill maintainers

- **Atomic rename across filesystems**: the implementation writes the temp file
  into `File.dirname(File.expand_path(path))` to stay on the same filesystem as
  the store. If `RBKV_STORE` points to a path whose parent dir does not yet
  exist, the first write will fail. The spec/tests always use an existing temp
  dir, so this is in-spec.
- **`parse_flat_object` in the impl vs the tests**: the hand-rolled parser is
  duplicated (tests carry their own copy). A future refactor could extract it to
  a shared `src/json_util.rb`, but that adds a second source file and is not
  needed for correctness.
- **Empty-file handling**: `read_store` treats an empty file as `{}`, which is
  safe but not tested explicitly. A corrupted store (partial write) is not
  handled; the spec says atomicity prevents corruption but does not mandate
  recovery from pre-existing corruption.
