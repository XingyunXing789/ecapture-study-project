// Package archtest contains architecture conformance tests ("fitness
// functions"): executable checks that fail CI when someone breaks a module
// boundary described in docs/ARCHITECTURE.md.
//
// Why tests instead of code review? Rules that live only in a document rot.
// Rules that fail the build are enforced on every push, for every future
// contributor, forever. This is the difference between an architecture you
// can *describe* and an architecture you can *maintain*.
//
// The rules mirror the layering of upstream gojue/ecapture:
//
//	cli          -> thin parsing layer, no business logic
//	runtime      -> the only orchestrator of the capture lifecycle
//	factory      -> probe registry; probes self-register here
//	probe/*      -> one isolated package per capture module
//	events       -> dispatcher between probes and output
//	output       -> encoders and writers
//	config       -> validated settings shared by every layer
//	domain       -> the contracts every layer depends on; depends on nothing
package archtest

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/XingyunXing789/ecapture-study-project"

type pkgInfo struct {
	ImportPath   string
	Imports      []string
	TestImports  []string
	XTestImports []string
}

// allImports returns every internal import (compile, test, and external test)
// of a package. Test files count: sharing test helpers across probe packages
// would reintroduce the exact coupling these rules forbid.
func (p pkgInfo) allImports() []string {
	return append(append(append([]string{}, p.Imports...), p.TestImports...), p.XTestImports...)
}

func (p pkgInfo) internalImports() []string {
	var out []string
	for _, imp := range p.allImports() {
		if strings.HasPrefix(imp, module+"/") {
			out = append(out, imp)
		}
	}
	return out
}

// isExternalImport reports whether imp belongs to a third-party module.
// Standard-library paths have no dot in their first element (context,
// encoding/json, net/http); module paths do (github.com/..., gopkg.in/...).
// Project imports are not external even though the module path has a dot.
func isExternalImport(imp string) bool {
	if imp == module || strings.HasPrefix(imp, module+"/") {
		return false
	}
	first := imp
	if i := strings.Index(first, "/"); i >= 0 {
		first = first[:i]
	}
	return strings.Contains(first, ".")
}

// facadePkg is shared probe infrastructure, not a capture module. It lives
// under internal/probe/ for cohesion with its only users, so the probe rules
// must distinguish "a probe module" from "the shared facade".
const facadePkg = module + "/internal/probe/facade"

// probeAllowedImports is the whitelist rule 3 enforces: the contracts, the
// registry, the shared eBPF support library, and the shared probe facade.
// Anything else a probe needs belongs behind one of those facades.
var probeAllowedImports = map[string]bool{
	module + "/internal/domain":   true,
	module + "/internal/factory":  true,
	module + "/internal/ebpfutil": true,
	facadePkg:                     true,
}

func listPackages(t *testing.T) []pkgInfo {
	t.Helper()

	// Always inspect the GOOS=linux dependency graph, on every platform.
	// The Linux graph is the superset: it includes the bpf_linux.go files
	// (and their imports) that build constraints hide on Windows, so a
	// boundary violation in eBPF-only code fails on a laptop too, not
	// only on Linux CI.
	cmd := exec.Command("go", "list", "-json", module+"/...")
	cmd.Env = append(os.Environ(), "GOOS=linux")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("go list failed: %v", err)
	}

	var pkgs []pkgInfo
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var p pkgInfo
		if err := dec.Decode(&p); err != nil {
			t.Fatalf("decoding go list output: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	if len(pkgs) == 0 {
		t.Fatal("go list returned no packages")
	}
	return pkgs
}

// isProbe reports whether pkg is a capture module. The shared facade package
// lives under internal/probe/ for cohesion but is infrastructure, not a
// module: modules may depend on it without violating rule 2.
func isProbe(pkg string) bool {
	return isProbeTree(pkg) && pkg != facadePkg
}

// isProbeTree reports whether pkg lives anywhere under internal/probe/
// (capture modules plus the shared facade infrastructure).
func isProbeTree(pkg string) bool {
	return strings.HasPrefix(pkg, module+"/internal/probe/")
}

// Rule 1: internal/domain is the bottom layer. It must not depend on any
// other project package; everything else may depend on it.
func TestDomainHasNoInternalDependencies(t *testing.T) {
	for _, p := range listPackages(t) {
		if p.ImportPath != module+"/internal/domain" {
			continue
		}
		if deps := p.internalImports(); len(deps) > 0 {
			t.Errorf("internal/domain must not import project packages, but imports: %v", deps)
		}
		return
	}
	t.Fatal("internal/domain package not found")
}

// Rule 1b: domain is the shared contract layer, so it must stay portable.
// A third-party dependency there would pull an implementation library into
// every layer (including mocks and the CLI) just to speak the contracts.
func TestDomainUsesOnlyStandardLibrary(t *testing.T) {
	for _, p := range listPackages(t) {
		if p.ImportPath != module+"/internal/domain" {
			continue
		}
		for _, imp := range p.Imports {
			if isExternalImport(imp) {
				t.Errorf("internal/domain imports third-party package %q — contracts must depend on the standard library only",
					imp)
			}
		}
		return
	}
	t.Fatal("internal/domain package not found")
}

// The helper itself is part of the guard: verify it separates stdlib paths
// from module paths before trusting the rule above.
func TestIsExternalImport(t *testing.T) {
	tests := []struct {
		imp      string
		external bool
	}{
		{"context", false},
		{"encoding/json", false},
		{"net/http", false},
		{"github.com/cilium/ebpf", true},
		{"gopkg.in/yaml.v3", true},
		{module + "/internal/domain", false},
		{module, false},
	}
	for _, tc := range tests {
		if got := isExternalImport(tc.imp); got != tc.external {
			t.Errorf("isExternalImport(%q) = %v, want %v", tc.imp, got, tc.external)
		}
	}
}

// Rule 2: probes are siblings, never dependents. A probe that imports another
// probe has stopped being a module and started being a tangle.
func TestProbesDoNotImportEachOther(t *testing.T) {
	for _, p := range listPackages(t) {
		if !isProbe(p.ImportPath) {
			continue
		}
		for _, imp := range p.internalImports() {
			if isProbe(imp) && imp != p.ImportPath {
				t.Errorf("%s imports sibling probe %s — probe packages must be isolated from each other",
					p.ImportPath, imp)
			}
		}
	}
}

// Rule 3: a probe package may only see the contracts (domain), the registry
// (factory), the shared eBPF support library (ebpfutil), and the shared probe
// facade. Anything else a probe needs belongs behind one of those facades.
// The facade itself is covered too (probe tree, not just modules): it may
// only reach for domain as well.
func TestProbesOnlyImportDomainFactoryAndEbpfutil(t *testing.T) {
	for _, p := range listPackages(t) {
		if !isProbeTree(p.ImportPath) {
			continue
		}
		for _, imp := range p.internalImports() {
			if !probeAllowedImports[imp] {
				t.Errorf("%s imports %s — probes may only import internal/domain, internal/factory, internal/ebpfutil and internal/probe/facade",
					p.ImportPath, imp)
			}
		}
	}
}

// Rule 4: dependencies point downward, never upward. The low-level packages
// (config, domain, events, factory, output, probes) must not know about the
// layers that use them (cli, runtime).
func TestLowLevelPackagesDoNotImportCliOrRuntime(t *testing.T) {
	forbidden := map[string]bool{
		module + "/cli":              true,
		module + "/cli/cmd":          true,
		module + "/internal/runtime": true,
	}
	lowLevel := func(pkg string) bool {
		return strings.HasPrefix(pkg, module+"/internal/") && pkg != module+"/internal/runtime"
	}
	for _, p := range listPackages(t) {
		if !lowLevel(p.ImportPath) {
			continue
		}
		for _, imp := range p.internalImports() {
			if forbidden[imp] {
				t.Errorf("%s (low-level) imports %s (high-level) — dependencies must point downward only",
					p.ImportPath, imp)
			}
		}
	}
}

// Rule 5: only registration points may touch the factory: the CLI (to list
// probes), the runtime (to create them), and the probes themselves (to
// self-register in init()).
func TestFactoryImportersAreRegistrationPoints(t *testing.T) {
	allowed := func(pkg string) bool {
		return pkg == module+"/cli" || pkg == module+"/cli/cmd" ||
			pkg == module+"/internal/runtime" || isProbe(pkg)
	}
	for _, p := range listPackages(t) {
		for _, imp := range p.internalImports() {
			if imp == module+"/internal/factory" && !allowed(p.ImportPath) {
				t.Errorf("%s imports internal/factory — only cli, runtime and probe registration code may do that",
					p.ImportPath)
			}
		}
	}
}

// Rule 6: the CLI layer stays thin: parse flags, build config, hand over to
// runtime.Runner. The moment cmd code touches events or output directly, the
// parsing layer has grown business logic.
func TestCLILayerIsThin(t *testing.T) {
	allowed := map[string]bool{
		module + "/internal/config":  true,
		module + "/internal/factory": true,
		module + "/internal/runtime": true,
		module + "/cli":              true,
		module + "/cli/cmd":          true,
	}
	for _, p := range listPackages(t) {
		if !strings.HasPrefix(p.ImportPath, module+"/cli") {
			continue
		}
		for _, imp := range p.internalImports() {
			if !allowed[imp] && !isProbe(imp) {
				// Blank imports of probe packages (registration) are fine.
				t.Errorf("%s imports %s — the CLI layer may only use config, factory, runtime and probe blank imports",
					p.ImportPath, imp)
			}
		}
	}
}

// TestModuleLayout is a tripwire: internal packages live under internal/,
// kernel code under kern/, and nobody adds a top-level package beside main.
func TestModuleLayout(t *testing.T) {
	for _, p := range listPackages(t) {
		rel := strings.TrimPrefix(p.ImportPath, module+"/")
		if rel == p.ImportPath { // the main module package itself
			continue
		}
		root := rel
		if i := strings.Index(rel, "/"); i >= 0 {
			root = rel[:i]
		}
		if root != "internal" && root != "cli" {
			t.Errorf("package %s lives outside internal/ and cli/ — top-level packages are not part of the layout", p.ImportPath)
		}
	}
}
