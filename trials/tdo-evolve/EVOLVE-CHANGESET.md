# EVOLVE change set

One reviewable set linking the spec delta, the ledger (intents + change_event), the regenerated tests, and the code.

```diff
diff --git a/trials/tdo-evolve/e2e/tdo_test.go b/trials/tdo-evolve/e2e/tdo_test.go
index 2c51bac..6d816a7 100644
--- a/trials/tdo-evolve/e2e/tdo_test.go
+++ b/trials/tdo-evolve/e2e/tdo_test.go
@@ -275,3 +275,47 @@ func Test_tdo_functional_012_unknown_command_exit2(t *testing.T) {
 		t.Fatalf("expected a diagnostic on stderr")
 	}
 }
+
+// tdo-functional-013 — count: a JSON object {"count":N} on stdout, exit 0.
+// operators: produces(json) + writes_to(stdout) + exits_with(0). Scaffold:
+// capture stdout/stderr separately, assert stdout parses as JSON and the
+// payload is not on stderr, exit 0, and count == number of tasks (empty -> 0).
+func Test_tdo_functional_013_count(t *testing.T) {
+	// empty store -> {"count":0}
+	s := store(t)
+	out, errs, code := run(t, s, "", "count")
+	if code != 0 {
+		t.Fatalf("count(empty) exit=%d, want 0", code)
+	}
+	var obj struct {
+		Count int `json:"count"`
+	}
+	if err := json.Unmarshal([]byte(out), &obj); err != nil {
+		t.Fatalf("count not a JSON object on stdout: %v\n%s", err, out)
+	}
+	if obj.Count != 0 {
+		t.Fatalf("empty store count=%d, want 0", obj.Count)
+	}
+	// produces(json) + writes_to(stdout): the JSON payload lands on stdout, not stderr.
+	if strings.Contains(errs, "\"count\"") {
+		t.Fatalf("count payload leaked onto stderr: %q", errs)
+	}
+
+	// add a couple of tasks; count must equal the number of tasks.
+	addTask(t, s, "alpha")
+	addTask(t, s, "beta")
+	want := len(listTasks(t, s))
+	if want != 2 {
+		t.Fatalf("setup: expected 2 tasks, got %d", want)
+	}
+	out, _, code = run(t, s, "", "count")
+	if code != 0 {
+		t.Fatalf("count exit=%d, want 0", code)
+	}
+	if err := json.Unmarshal([]byte(out), &obj); err != nil {
+		t.Fatalf("count not a JSON object on stdout: %v\n%s", err, out)
+	}
+	if obj.Count != want {
+		t.Fatalf("count=%d, want %d (number of tasks)", obj.Count, want)
+	}
+}
diff --git a/trials/tdo-evolve/main.go b/trials/tdo-evolve/main.go
index 8271191..4328492 100644
--- a/trials/tdo-evolve/main.go
+++ b/trials/tdo-evolve/main.go
@@ -111,7 +111,7 @@ func main() {
 
 func run(args []string, stdin *os.File, stdout, stderr *os.File) int {
 	if len(args) == 0 {
-		fmt.Fprintln(stderr, "Error: no command (try: version, add, list, done, rm)")
+		fmt.Fprintln(stderr, "Error: no command (try: version, add, list, count, done, rm)")
 		return exitUsage
 	}
 	path := storePath()
@@ -149,6 +149,15 @@ func run(args []string, stdin *os.File, stdout, stderr *os.File) int {
 		json.NewEncoder(stdout).Encode(s.Tasks)
 		return exitOK
 
+	case "count":
+		s, err := load(path)
+		if err != nil {
+			fmt.Fprintln(stderr, "Error: "+err.Error())
+			return exitUsage
+		}
+		json.NewEncoder(stdout).Encode(map[string]int{"count": len(s.Tasks)})
+		return exitOK
+
 	case "done":
 		if len(args) < 2 {
 			return usage("done requires a task id")
diff --git a/trials/tdo-evolve/spec.md b/trials/tdo-evolve/spec.md
index fd48974..2258cc3 100644
--- a/trials/tdo-evolve/spec.md
+++ b/trials/tdo-evolve/spec.md
@@ -59,6 +59,13 @@ human diagnostics go to stderr.
 - text: prints a JSON array of all tasks (id, text, done) on stdout, exits 0.
   an empty store prints `[]`.
 
+### tdo > count
+
+- path: count
+- output: json
+- text: prints the number of tasks as a JSON object `{"count":N}` on stdout,
+  exits 0. an empty store prints `{"count":0}`.
+
 ### tdo > done
 
 - path: done
diff --git a/trials/tdo-evolve/tests/intent-map.yaml b/trials/tdo-evolve/tests/intent-map.yaml
index d4ea328..c07a2f3 100644
--- a/trials/tdo-evolve/tests/intent-map.yaml
+++ b/trials/tdo-evolve/tests/intent-map.yaml
@@ -1,7 +1,7 @@
 # tdo — the single ledger (new-format). Seeded by describe (intents), completed
 # by test (suite + review). One append-only history. See skills/test.md.
 spec: spec.md
-spec_sha256: f2d91a7c40f9f50168a8341ed7b0d1b244b906bac810d19bbf7bc44909901fa2
+spec_sha256: 7218cf8a0337b63cc26448d918a2de43d2e24b360f89175ee205dd428a4e30e4
 domain: cli-tool
 stack: go
 module_root: .
@@ -117,6 +117,16 @@ intents:
       - exits_with: 2
       - writes_to: stderr
     interpretation_dependent: false
+  - id: tdo-functional-013
+    description: "count prints the number of tasks as a JSON object {\"count\":N} on stdout (empty store -> {\"count\":0}), exit 0"
+    category: functional
+    tier: required
+    source_fields: [commands.count]
+    operators_used:
+      - produces: json
+      - writes_to: stdout
+      - exits_with: 0
+    interpretation_dependent: false
 
 non_firing_rules:
   - { group: api, rule: api-auth, reason: "no `## api` auth declared — tdo is a local store" }
@@ -144,17 +154,17 @@ suite:
       the build is covered by TestMain + the compile gate, not a Test_ row)
     vacuous: []
   freeze:
-    frozen_at: 2026-06-13
-    manifest_sha256: 73ef3d9fc5cf4ba574bb1424dba2ac0d059fdfff8f4b2d8124ebe2e4aa07ff39
+    frozen_at: 2026-06-14
+    manifest_sha256: 7e8835194edfa90a643e9beea6cb3447080d70507e4747e2d9ee60bdf2033ca6
     receipt: { decision: "freeze the suite", options_presented: ["approve", "revise"], chosen: "approve", rationale: "manifest reviewed; 12 intents, plain-language lines accurate", decided_by: operator, date: 2026-06-13 }
   oracles:
-    - { file: tdo_test.go, sha256: 52cbeadc1a934d4e149ccb60b8a8e27d8272de468d81fd61454842ab74374980 }
+    - { file: tdo_test.go, sha256: 0d629d3ae0a6a557cc0cbfdc562e2506fe75434e7a34f0537e0db3b4d3d56c2c }
   review:
     verdict: ready
-    reviewed_at: 2026-06-13
-    reviewer: "manual dogfood (single session; not a separate model family — recorded honestly)"
+    reviewed_at: 2026-06-14
+    reviewer: "workflow re-review (sonnet; evolve change)"
     files:
-      - { file: tdo_test.go, sha256: 52cbeadc1a934d4e149ccb60b8a8e27d8272de468d81fd61454842ab74374980 }
+      - { file: tdo_test.go, sha256: 0d629d3ae0a6a557cc0cbfdc562e2506fe75434e7a34f0537e0db3b4d3d56c2c }
     compile_gate:
       command: "go vet ./..."
       run_from: "."
@@ -163,11 +173,15 @@ suite:
         (clean)
     race_gate:
       triggered_by: "not triggered"
-    intents_reviewed: 12
+    intents_reviewed: 13
     failures: []
     flags: []
     contamination_scan:
       consumed: [spec.md, tests/intent-map.yaml, e2e/tdo_test.go, domains/operators.md, domains/common.md]
       result: clean
 
-history: []
+history:
+  - kind: change_event
+    summary: "added the count command"
+    date: 2026-06-14
+    intents_added: [tdo-functional-013]

```
