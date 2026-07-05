package main

// bundle — role-scoped, deterministic, byte-faithful assembly of the corpus the
// agent consumes, plus the build-lock provenance file. A faithful port of
// intentpkg.py's write_bundle / write_build_lock / frontmatter helpers. The
// redaction (which sections each role does and does NOT receive) is mechanical
// here, not trusted to the agent.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var domainsList = []string{"cli-tool", "service", "mcp-server"}

// stacksList is the set of language stack adapters shipped in a bundle. Like the
// domain files, all are shipped (the agent picks the one matching the target's
// language); kept embed-safe as an explicit list rather than a glob.
var stacksList = []string{"go", "rust", "python", "ruby"}

func isValidRole(role string) bool {
	switch role {
	case "author", "test", "build", "review":
		return true
	}
	return false
}

// frontmatter reads the leading `---` YAML frontmatter as a flat string map —
// the only spec inspection the bundler does. Mirrors intentpkg.py's frontmatter.
func frontmatter(text string) map[string]string {
	out := map[string]string{}
	if !strings.HasPrefix(text, "---") {
		return out
	}
	parts := strings.SplitN(text, "---", 3)
	if len(parts) < 3 {
		return out
	}
	for _, line := range pySplitlines(parts[1]) {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") || !strings.Contains(line, ":") {
			continue
		}
		k, v, _ := strings.Cut(line, ":")
		if i := strings.Index(v, "  #"); i != -1 { // strip a clear inline trailing comment
			v = v[:i]
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

// frontmatterHas reports whether a key is present (mirrors dict.get vs absence,
// needed for byte-faithful error text on the missing-domain path).
func frontmatterHas(text, key string) (string, bool) {
	fm := frontmatter(text)
	v, ok := fm[key]
	return v, ok
}

func frontmatterBlock(text string) string {
	if !strings.HasPrefix(text, "---") {
		return ""
	}
	parts := strings.SplitN(text, "---", 3)
	if len(parts) < 3 {
		return ""
	}
	return "---" + parts[1] + "---"
}

func manifestText(role, domain string) string {
	skill := map[string]string{
		"author": "skills/describe.md",
		"test":   "skills/test.md",
		"build":  "skills/build.md",
		"review": "skills/test.md (## review context only)",
	}[role]
	out := "# intentpkg bundle — role: " + role + "\n\n" +
		"the agent is the runtime. read skills/INVARIANTS.md first, then run this " +
		"role's skill against the target repo. intentpkg assembled these files; " +
		"it does no derivation, test authoring, or code generation.\n\n" +
		"- pipeline order: describe -> test -> build\n" +
		"- this bundle's stage skill: " + skill + "\n"
	if domain == "all" {
		out += "- domain: classify during describe (all domain files shipped)\n"
	} else {
		out += "- domain: " + domain + "\n"
	}
	out += "- invariants: skills/INVARIANTS.md (read before any stage skill)\n"
	return out
}

// guardBundleOverwrite refuses to delete an existing non-empty --out directory
// unless it already looks like a prior bundle (has a MANIFEST.md) or --force is
// set. An empty directory, or one that is already a bundle, is safe to replace —
// this is a data-loss guard for `--out` pointed at a stranger's directory.
func guardBundleOverwrite(out string, force bool) error {
	if force {
		return nil
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil // empty dir — safe to replace
	}
	if fi, err := os.Stat(filepath.Join(out, "MANIFEST.md")); err == nil && !fi.IsDir() {
		return nil // a prior bundle — safe to replace
	}
	return fmt.Errorf("refusing to overwrite non-bundle directory %s (pass --force to override)", out)
}

func writeBundle(specPath, out, role, target string, force bool) error {
	if !isValidRole(role) {
		return fmt.Errorf("--role must be one of author|test|build|review, got %s", pyRepr(role))
	}

	var specText, domain string
	if role == "author" {
		domain = "all"
	} else {
		if specPath == "" {
			return fmt.Errorf("--role %s needs a spec.md path as the positional argument", role)
		}
		b, err := os.ReadFile(specPath)
		if err != nil {
			return fmt.Errorf("spec not found: %s", specPath)
		}
		specText = normalizeNewlines(string(b)) // match Python read_text (universal newlines)
		dv, dok := frontmatterHas(specText, "domain")
		domain = dv
		if !sliceContains(domainsList, domain) {
			rep := "None"
			if dok {
				rep = pyRepr(dv)
			}
			return fmt.Errorf("spec frontmatter `domain:` must be one of ('cli-tool', 'service', 'mcp-server'), got %s", rep)
		}
	}

	if fi, err := os.Stat(out); err == nil {
		if fi.IsDir() {
			if err := guardBundleOverwrite(out, force); err != nil {
				return err
			}
		} else if !force {
			// `out` is an existing regular file, not a bundle dir: refuse to blow it
			// away without an explicit --force (same data-loss posture as the
			// non-bundle-directory guard above).
			return fmt.Errorf("refusing to overwrite existing file %s (pass --force)", out)
		}
		if err := os.RemoveAll(out); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}

	files := map[string]string{}
	add := func(rel string) error {
		c, err := readCorpus(rel)
		if err != nil {
			return err
		}
		files[rel] = c
		return nil
	}

	files["MANIFEST.md"] = manifestText(role, domain)
	if err := add("skills/INVARIANTS.md"); err != nil {
		return err
	}

	switch role {
	case "author":
		for _, r := range []string{"skills/describe.md", "domains/common.md", "domains/operators.md"} {
			if err := add(r); err != nil {
				return err
			}
		}
		for _, d := range domainsList { // ship ALL domain files (extraction kept) — describe classifies
			if err := add("domains/" + d + ".md"); err != nil {
				return err
			}
		}
		for _, s := range stacksList {
			if err := add("domains/_stacks/" + s + ".md"); err != nil {
				return err
			}
		}
	case "test":
		if err := add("skills/test.md"); err != nil {
			return err
		}
		files["spec.md"] = specText // author needs the extraction-notes to not re-ask
		for _, r := range []string{"domains/common.md", "domains/operators.md"} {
			if err := add(r); err != nil {
				return err
			}
		}
		dc, err := readCorpus("domains/" + domain + ".md")
		if err != nil {
			return err
		}
		files["domains/"+domain+".md"] = stripSection(dc, "## extraction")
		for _, s := range stacksList {
			if err := add("domains/_stacks/" + s + ".md"); err != nil {
				return err
			}
		}
	case "build":
		if err := add("skills/build.md"); err != nil {
			return err
		}
		files["spec.md"] = stripSection(specText, "## extraction-notes") // no authoring residue
		for _, r := range []string{"domains/common.md", "domains/operators.md"} {
			if err := add(r); err != nil {
				return err
			}
		}
		dc, err := readCorpus("domains/" + domain + ".md")
		if err != nil {
			return err
		}
		files["domains/"+domain+".md"] = stripSection(dc, "## extraction")
		for _, s := range stacksList {
			if err := add("domains/_stacks/" + s + ".md"); err != nil {
				return err
			}
		}
	case "review":
		tm, err := readCorpus("skills/test.md")
		if err != nil {
			return err
		}
		review := sectionSlice(tm, "## review context")
		if review == "" {
			return fmt.Errorf("could not locate '## review context' in skills/test.md")
		}
		files["skills/test.md"] = frontmatterBlock(tm) + "\n\n" + review
		files["spec.md"] = stripSection(specText, "## extraction-notes")
		for _, r := range []string{"domains/common.md", "domains/operators.md"} {
			if err := add(r); err != nil {
				return err
			}
		}
	}

	rels := make([]string, 0, len(files))
	for rel := range files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		dst := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, []byte(files[rel]), 0o644); err != nil {
			return err
		}
	}

	fmt.Printf("bundled role=%s domain=%s -> %s/ (%d files)\n", role, domain, filepath.Clean(out), len(files))

	if target != "" {
		return writeBuildLock(target, out, domain)
	}
	return nil
}

func writeBuildLock(repo, bundleDir, domain string) error {
	if fi, err := os.Stat(repo); err != nil || !fi.IsDir() {
		return fmt.Errorf("--target repo not found: %s", repo)
	}
	lines := []string{
		"# build-lock.yaml — provenance for this repo's bundle (intentpkg)",
		"# bundled: is the date the driver assembled this bundle. frozen:/built: are",
		"# stamped by the agent harness at those stages; model_ids come from its API",
		"# metadata (never self-reported). The driver makes no model calls — it leaves",
		"# frozen:/built: and every model_id null.",
		"domain: " + domain,
		"bundle_files:",
	}

	var rels []string
	if err := filepath.WalkDir(bundleDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(bundleDir, p)
		if err != nil {
			return err
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	}); err != nil {
		return err
	}
	sort.Strings(rels)
	for _, rel := range rels {
		h, err := sha256File(filepath.Join(bundleDir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("  - {file: %s, sha256: %s}", rel, h))
	}

	lines = append(lines, "skills:")
	root := driverRoot()
	skillFiles, _ := filepath.Glob(filepath.Join(root, "skills", "*.md"))
	sort.Strings(skillFiles)
	for _, sk := range skillFiles {
		b, err := os.ReadFile(sk)
		if err != nil {
			return err
		}
		fm := frontmatter(string(b))
		ver, ok := fm["version"]
		if !ok {
			ver = "unknown"
		}
		stem := strings.TrimSuffix(filepath.Base(sk), ".md")
		lines = append(lines, fmt.Sprintf("  - {skill: %s, version: %s}", stem, ver))
	}

	var corpus []string
	d1, _ := filepath.Glob(filepath.Join(root, "domains", "*.md"))
	d2, _ := filepath.Glob(filepath.Join(root, "domains", "_stacks", "*.md"))
	corpus = append(corpus, d1...)
	corpus = append(corpus, d2...)
	sort.Strings(corpus)
	var concat strings.Builder
	for _, p := range corpus {
		h, err := sha256File(p)
		if err != nil {
			return err
		}
		concat.WriteString(h)
	}
	lines = append(lines, "corpus_sha256: "+sha256Text(concat.String()))
	lines = append(lines, fmt.Sprintf("dates: {bundled: %s, frozen: null, built: null}", time.Now().UTC().Format("2006-01-02")))
	lines = append(lines, "model_ids: {describe: null, test_author: null, reviewer: null, builder: null}")
	lines = append(lines, "driver_version: "+driverVersion())

	outPath := filepath.Join(repo, "build-lock.yaml")
	if err := os.WriteFile(outPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", outPath)
	return nil
}
