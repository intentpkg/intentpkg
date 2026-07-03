# examples

There is no committed bundle snapshot. A committed bundle goes stale against the
skills and corpus it was generated from (and then quietly falsifies the
determinism claim), so the example is the **command that generates one**, and
the harness asserts the regeneration is byte-faithful.

Generate a build bundle for the kv golden:

```bash
./intentpkg bundle trials/kv/spec.md --role build --out /tmp/kv-bundle
```

That produces the role-scoped file set an agent runs: `MANIFEST.md`,
`skills/INVARIANTS.md`, the stage skill, `spec.md`, and the domain data
(`domains/common.md`, `domains/operators.md`, the domain file with its
`## extraction` section stripped, and the stack adapter). Other roles:

```bash
./intentpkg bundle cli-tool            --role author --out /tmp/kv-author   # describe stage (no spec — it is the output)
./intentpkg bundle trials/kv/spec.md   --role test   --out /tmp/kv-test     # test author context
./intentpkg bundle trials/kv/spec.md   --role review --out /tmp/kv-review   # redacted reviewer context
```

The bundler is deterministic (same inputs → byte-identical output) and faithful
(each bundled file equals its source, except the deliberately stripped
sections). `regression/run.sh`'s bundle guard and `./intentpkg verify` both
enforce this on every run, so the property is checked rather than advertised —
no snapshot to drift.
