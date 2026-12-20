// Package explainer holds "SMSBE architecture", the interactive architecture course in
// this folder (index.html). It has no Go code of its own: this test keeps the course
// honest. It runs with every `go test ./...`, which the deploy workflow runs before
// it ships, so a change that makes the course wrong fails the deploy until the
// course is updated with it.
//
// What it checks:
//   - every code reference in lessons/*.js and menus.js ("path::Symbol") still
//     exists: the file is there and, for Go, the func, method, type, const or var is
//     still declared in it; a reference that pins a value ("path::Name=1000") still
//     has that value;
//   - every operation the backend serves (generated handler or hand-mounted chi route)
//     or stubs with 501 is placed on a screen in menus.js, and menus.js says correctly
//     how it is served and in which file;
//   - every lesson file is loaded by index.html.
//
// How to fix a failure: docs/explainer/README.md.
package explainer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const root = "../.."

// A path has an extension, or is one of the extensionless build files; it may start
// with a dot (.github/...).
//
// A Go reference may pin a value: 'internal/sending/coalesce.go::coalesceMaxBatch=1000'.
// The declaration's right-hand side must then equal it (spaces, underscores and a
// trailing comment ignored), so a lesson that quotes a constant fails when it changes.
// Operators' own documents may have spaces, '&' or brackets in their names; only those
// (pdf, docx, xlsx, md under docs/ or documentation/) may, so prose is never read as a path.
var refRe = regexp.MustCompile(`['"](\.?[A-Za-z0-9_][A-Za-z0-9_./-]*?(?:\.[a-z]+|Dockerfile|Makefile)|(?:docs|documentation)/[A-Za-z0-9_./ &()-]+?\.(?:pdf|docx|xlsx|md))(?:::([A-Za-z0-9_.]+)(?:=([^'"]+))?)?['"]`)

// contentFiles are the files whose references are checked.
func contentFiles(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("lessons/*.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no lesson files found in lessons/: %v", err)
	}
	files = append(files, "menus.js")
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		out[f] = string(b)
	}
	return out
}

// codeRef is one "path::Symbol" found in the course.
type codeRef struct{ path, sym, pin, where string }

func refs(t *testing.T) []codeRef {
	var out []codeRef
	for f, src := range contentFiles(t) {
		for _, m := range refRe.FindAllStringSubmatch(src, -1) {
			p := m[1]
			// Only paths into this repo: a known top-level folder or file.
			top := strings.SplitN(p, "/", 2)[0]
			switch top {
			case "cmd", "internal", "db", "deploy", "scripts", ".github", "docs", "Makefile", "go.mod":
			default:
				continue
			}
			out = append(out, codeRef{p, m[2], m[3], f})
		}
	}
	return out
}

func declared(src, sym string) bool {
	q := regexp.QuoteMeta
	if typ, meth, ok := strings.Cut(sym, "."); ok {
		re := regexp.MustCompile(`(?m)^func\s*\(\s*\w*\s*\*?` + q(typ) + `(?:\[[^\]]*\])?\s*\)\s*` + q(meth) + `\s*[\[(]`)
		return re.MatchString(src)
	}
	for _, pat := range []string{
		`(?m)^func\s+` + q(sym) + `\s*[\[(]`,                        // func Name(
		`(?m)^(?:type|const|var)\s+` + q(sym) + `\b`,                // type Name / const Name
		`(?m)^\t` + q(sym) + `(?:\s*,\s*\w+)*\s*(?:=|[A-Za-z*\[(])`, // inside a const/var/type block (or a field)
		`(?m)^\t` + q(sym) + `\s*$`,                                 // iota const
	} {
		if regexp.MustCompile(pat).MatchString(src) {
			return true
		}
	}
	return false
}

// valueOf returns the right-hand side of `sym = value` declared at the top of a line
// (a const, a var, or an entry in a const/var block), without a trailing comment.
func valueOf(src, sym string) (string, bool) {
	re := regexp.MustCompile(`(?m)^(?:\t|(?:const|var)\s+)` + regexp.QuoteMeta(sym) + `(?:\s+[A-Za-z0-9_.*\[\]]+)?\s*=\s*(.+)$`)
	m := re.FindStringSubmatch(src)
	if m == nil {
		return "", false
	}
	v, _, _ := strings.Cut(m[1], "//")
	return strings.TrimSpace(v), true
}

func squash(s string) string { return strings.NewReplacer(" ", "", "_", "", "\t", "").Replace(s) }

func TestCodeReferencesExist(t *testing.T) {
	cache := map[string]string{}
	var bad []string
	all := refs(t)
	if len(all) < 20 {
		t.Fatalf("found only %d code references; the reference pattern or the lessons are broken", len(all))
	}
	for _, r := range all {
		full := filepath.Join(root, r.path)
		st, err := os.Stat(full)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %s no longer exists", r.where, r.path))
			continue
		}
		if r.sym == "" || st.IsDir() {
			continue
		}
		src, ok := cache[full]
		if !ok {
			b, _ := os.ReadFile(full)
			src = string(b)
			cache[full] = src
		}
		if strings.HasSuffix(r.path, ".go") {
			if !declared(src, r.sym) {
				bad = append(bad, fmt.Sprintf("%s: %s no longer declares %s", r.where, r.path, r.sym))
			} else if r.pin != "" {
				if got, ok := valueOf(src, r.sym); !ok {
					bad = append(bad, fmt.Sprintf("%s: %s::%s pins a value but has no `= value` to compare", r.where, r.path, r.sym))
				} else if squash(got) != squash(r.pin) {
					bad = append(bad, fmt.Sprintf("%s: %s::%s is now %q; the lesson says %q", r.where, r.path, r.sym, got, r.pin))
				}
			}
		} else if r.pin != "" {
			bad = append(bad, fmt.Sprintf("%s: a value can only be pinned on a Go declaration (%s)", r.where, r.path))
		} else if !strings.Contains(src, r.sym) {
			bad = append(bad, fmt.Sprintf("%s: %s no longer mentions %s", r.where, r.path, r.sym))
		}
	}
	report(t, "code references that no longer match the code", bad)
}

// menus.js is `RELAY.menus = <JSON>;` so it can be loaded without a server and read here.
type menuOp struct {
	M, P, Op, File string
	// Impl says how the backend serves it: true (a generated strict handler,
	// `func (s *Server) <Op>`), "mounted" (a chi route in File, registered after the
	// generated routes), "stub" (the generated 501) or "new" (only in the frontend's
	// contract so far: the backend answers 404).
	Impl any
}
type menuItem struct {
	Key, Label string
	Ops        []menuOp
}
type menuGroup struct {
	Group string
	Items []menuItem
}

func menus(t *testing.T) map[string][]menuGroup {
	b, err := os.ReadFile("menus.js")
	if err != nil {
		t.Fatalf("read menus.js: %v", err)
	}
	s := string(b)
	i := strings.Index(s, "RELAY.menus =")
	if i < 0 {
		t.Fatal("menus.js must start its data with `RELAY.menus =`")
	}
	s = strings.TrimSpace(s[i+len("RELAY.menus ="):])
	s = strings.TrimSuffix(s, ";")
	var m map[string][]menuGroup
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("menus.js is not valid JSON after `RELAY.menus =`: %v", err)
	}
	return m
}

var (
	// Signatures often wrap after the first parameter, so \s spans newlines.
	serverRe = regexp.MustCompile(`(?m)^func \(s \*Server\) ([A-Z][A-Za-z0-9]*)\(\s*\w+ context\.Context,\s*\w+ gen\.([A-Za-z0-9]+)RequestObject\)`)
	stubRe   = regexp.MustCompile(`(?m)^func \(Unimplemented\) ([A-Z][A-Za-z0-9]*)\(`)
	mountRe  = regexp.MustCompile(`\br\.(Get|Post|Put|Patch|Delete)\("(/v1/[^"]*)"`)
)

type backend struct {
	impl   map[string]string // operation -> file of its strict handler
	stub   map[string]bool   // in the embedded contract, no strict handler
	mounts map[string]string // "GET /v1/..." -> file that mounts it
}

func readBackend(t *testing.T) backend {
	be := backend{map[string]string{}, map[string]bool{}, map[string]string{}}
	files, _ := filepath.Glob(filepath.Join(root, "internal/api/*.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		rel, _ := filepath.Rel(root, f)
		rel = filepath.ToSlash(rel)
		for _, m := range serverRe.FindAllStringSubmatch(src, -1) {
			if m[1] == m[2] {
				be.impl[m[1]] = rel
			}
		}
		for _, m := range stubRe.FindAllStringSubmatch(src, -1) {
			be.stub[m[1]] = true
		}
		for _, m := range mountRe.FindAllStringSubmatch(src, -1) {
			if strings.HasPrefix(m[2], "/v1/dev/") { // dev-only, never served in production
				continue
			}
			be.mounts[strings.ToUpper(m[1])+" "+m[2]] = rel
		}
	}
	for op := range be.impl {
		delete(be.stub, op)
	}
	if len(be.impl) < 100 || len(be.mounts) < 10 {
		t.Fatalf("found only %d handlers and %d mounted routes; the patterns in this test no longer match internal/api", len(be.impl), len(be.mounts))
	}
	return be
}

func TestEveryOperationIsOnAScreen(t *testing.T) {
	be := readBackend(t)
	placedOp, placedRoute := map[string]bool{}, map[string]bool{}
	var bad []string
	for side, groups := range menus(t) {
		for _, g := range groups {
			for _, it := range g.Items {
				for _, o := range it.Ops {
					route := strings.ToUpper(o.M) + " " + o.P
					placedRoute[route] = true
					if o.Op != "" {
						placedOp[o.Op] = true
					}
					where := fmt.Sprintf("menus.js %s › %s › %s › %s %s", side, g.Group, it.Label, route, o.Op)
					file, isImpl := be.impl[o.Op]
					mountFile, isMounted := be.mounts[route]
					switch o.Impl {
					case true:
						if !isImpl {
							bad = append(bad, where+`: marked built, but no (s *Server) handler exists`)
						} else if o.File != file {
							bad = append(bad, fmt.Sprintf(`%s: "File" should be %s`, where, file))
						}
					case "mounted":
						if !isMounted {
							bad = append(bad, where+`: marked "mounted", but no chi route registers it`)
						} else if o.File != mountFile {
							bad = append(bad, fmt.Sprintf(`%s: "File" should be %s`, where, mountFile))
						}
					case "stub":
						if isImpl || isMounted {
							bad = append(bad, where+`: marked as a 501 stub, but it is built now`)
						} else if !be.stub[o.Op] {
							bad = append(bad, where+`: marked as a 501 stub, but it is not in the embedded contract`)
						}
					case "new":
						if isImpl || isMounted || be.stub[o.Op] {
							bad = append(bad, where+`: marked "new", but the backend has it now`)
						}
					default:
						bad = append(bad, where+`: "Impl" must be true, "mounted", "stub" or "new"`)
					}
				}
			}
		}
	}
	for op, file := range be.impl {
		if !placedOp[op] {
			bad = append(bad, fmt.Sprintf("%s (built in %s) is on no screen in menus.js", op, file))
		}
	}
	for op := range be.stub {
		if !placedOp[op] {
			bad = append(bad, fmt.Sprintf("%s (in the contract, no strict handler) is on no screen in menus.js", op))
		}
	}
	for route, file := range be.mounts {
		if !placedRoute[route] {
			bad = append(bad, fmt.Sprintf("%s (mounted in %s) is on no screen in menus.js", route, file))
		}
	}
	report(t, "operations the course gets wrong or leaves out", bad)
}

func TestEveryLessonFileIsLoaded(t *testing.T) {
	html, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("lessons/*.js")
	var bad []string
	for _, f := range files {
		if !strings.Contains(string(html), `src="`+filepath.ToSlash(f)+`"`) {
			bad = append(bad, f+" is not loaded by index.html")
		}
	}
	report(t, "lesson files the page never loads", bad)
}

func report(t *testing.T, what string, bad []string) {
	t.Helper()
	if len(bad) == 0 {
		return
	}
	sort.Strings(bad)
	t.Errorf("docs/explainer is out of date with the code: %d %s.\n  %s\nUpdate the course in the same change (see docs/explainer/README.md).",
		len(bad), what, strings.Join(bad, "\n  "))
}
