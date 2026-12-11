package claygo

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestSceneParity guards against drift between the lists of scene names:
//
//  1. The committed testdata/*.golden.json files (the C oracle's regression
//     net).
//  2. The Go-side scene builders: goldenScenes (single-frame) in scenes_test.go
//     plus goldenTransitionScenes (multi-frame) in scenes_transition_test.go
//     for the upstream corpus, nativeScenes in native_clip_test.go for native
//     corrections, and extensionScenes in scenes_ext_test.go for extensions.
//  3. The oracle binaries' --list output, if they have been built: oracle
//     (patched header) lists everything, oracle-upstream (verbatim header)
//     lists upstream only, and oracle-native lists upstream plus corrections.
//
// Any mismatch means somebody added a scene on one side without the other.
// The Go and golden-file check is mandatory; the oracle-binary checks are
// best-effort and are skipped if the binaries have not been compiled.
func TestSceneParity(t *testing.T) {
	goldenNames, _ := listGoldenFiles(t)
	upstreamNames := append(keys(goldenScenes), transitionKeys(goldenTransitionScenes)...)
	nativeNames := append(slices.Clone(upstreamNames), transitionKeys(nativeScenes)...)
	sceneNames := append(slices.Clone(nativeNames), extensionKeys(extensionScenes)...)
	slices.Sort(goldenNames)
	slices.Sort(upstreamNames)
	slices.Sort(sceneNames)

	checkParity(t, "Go scene tables", sceneNames, "testdata", goldenNames)

	if oracleNames, ok := oracleList(t, "oracle"); ok {
		checkParity(t, "oracle --list", oracleNames, "testdata", goldenNames)
		checkParity(t, "oracle --list", oracleNames, "Go scene tables", sceneNames)
	}
	if upstreamListed, ok := oracleList(t, "oracle-upstream"); ok {
		checkParity(t, "oracle-upstream --list", upstreamListed, "upstream Go scene tables", upstreamNames)
		for _, name := range upstreamListed {
			if strings.HasPrefix(name, extensionScenePrefix) {
				t.Errorf("oracle-upstream --list has extension scene %q; it must only know the upstream corpus", name)
			}
		}
	}
	if nativeListed, ok := oracleList(t, "oracle-native"); ok {
		checkParity(t, "oracle-native --list", nativeListed, "native and upstream Go scenes", nativeNames)
	}
}

// This compares builds with and without any extension implementation, including
// scenes that actually exercise native corrections. The disabled variant sends
// zero-axis entries through configuration copying in every scene declaration,
// and the full-opacity variant sets an opacity of 1 in every one that sets
// none.
func TestExtensionsPreserveNativeBaseline(t *testing.T) {
	_, nativeAvailable := oracleList(t, "oracle-native")
	_, extendedAvailable := oracleList(t, "oracle")
	if !nativeAvailable || !extendedAvailable {
		return
	}
	names := append(keys(goldenScenes), transitionKeys(goldenTransitionScenes)...)
	names = append(names, transitionKeys(nativeScenes)...)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			want := runOracleScene(t, "oracle-native", name)
			for _, args := range [][]string{{name}, {"--disabled-clip-scopes", name}, {"--full-opacity", name}} {
				got := runOracleScene(t, "oracle", args...)
				if !bytes.Equal(got, want) {
					t.Fatalf("extensions change native baseline with arguments %v", args)
				}
			}
		})
	}
}

// Compare render JSON only after checking process status and diagnostics.
// Matching error output from two broken builds is never evidence of parity.
func runOracleScene(t *testing.T, binary string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("./"+filepath.Join("oracle", binary), args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", binary, args, err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("%s %v wrote unexpected diagnostics:\n%s", binary, args, stderr.String())
	}
	if !json.Valid(out) {
		t.Fatalf("%s %v did not produce valid render JSON", binary, args)
	}
	return out
}

func TestOracleEngineErrorsAreFatal(t *testing.T) {
	for _, binary := range []string{"oracle-upstream", "oracle-native", "oracle"} {
		t.Run(binary, func(t *testing.T) {
			if _, available := oracleList(t, binary); !available {
				return
			}
			// The root, row and three children cannot fit this declaration
			// budget. Exercise the engine's actual capacity error callback.
			cmd := exec.Command("./"+filepath.Join("oracle", binary), "--max-elements", "4", "row_3_fixed")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			// Status 1 is left to a scene's own assertions, which verify
			// counts as output that differs.
			if exit, exited := err.(*exec.ExitError); !exited || exit.ExitCode() != 3 || !strings.Contains(stderr.String(), "[clay error]") {
				t.Fatalf("capacity failure did not fail the oracle as an engine error: %v\n%s", err, stderr.String())
			}
			if len(out) != 0 {
				t.Fatal("failed oracle emitted render JSON that could be mistaken for a golden")
			}
		})
	}
}

// oracleList runs oracle/<binary> --list, or reports false (after logging a
// skip reason) when the binary has not been built.
func oracleList(t *testing.T, binary string) ([]string, bool) {
	t.Helper()
	path := filepath.Join("oracle", binary)
	if _, err := os.Stat(path); err != nil {
		// A missing binary is fine on a developer machine, but CI builds them all
		// before running go test (see .github/workflows/ci.yml); skipping
		// there would let a scene dropped from main.c hide behind its stale
		// golden, since regenerate never deletes files.
		if os.Getenv("CI") != "" {
			t.Fatalf("%s --list cross-check needs the binary under CI: %v (run make -C oracle all first)", binary, err)
		}
		t.Logf("skipping %s --list cross-check: %v", binary, err)
		return nil, false
	}
	out, err := exec.Command("./"+path, "--list").Output()
	if err != nil {
		t.Fatalf("run %s --list: %v", path, err)
	}
	names := splitNonEmpty(string(out))
	slices.Sort(names)
	return names, true
}

// listGoldenFiles returns the scenes that have a golden, and separately the
// upstream scenes that also have a native golden.
func listGoldenFiles(t *testing.T) (scenes, corrected []string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join("testdata", "*.golden.json"))
	if err != nil {
		t.Fatalf("glob goldens: %v", err)
	}
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".golden.json")
		if scene, found := strings.CutSuffix(name, nativeGoldenSuffix); found {
			corrected = append(corrected, scene)
		} else {
			scenes = append(scenes, name)
		}
	}
	return scenes, corrected
}

// correctedScenes reads oracle/CORRECTED_SCENES by the rule the Makefile's
// awk program follows: fields are split at spaces and tabs, a line whose
// first field starts with # is a comment, every other line is a scene and
// its patch, and no scene is listed twice.
func correctedScenes(t *testing.T) (scenes []string, patches map[string]string) {
	t.Helper()
	list, err := os.ReadFile(filepath.Join("oracle", "CORRECTED_SCENES"))
	if err != nil {
		t.Fatal(err)
	}
	patches = map[string]string{}
	for line := range strings.SplitSeq(string(list), "\n") {
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) != 2 {
			t.Fatalf("malformed line %q: want a scene and its patch", line)
		}
		if _, listed := patches[fields[0]]; listed {
			t.Fatalf("%s is listed twice", fields[0])
		}
		scenes = append(scenes, fields[0])
		patches[fields[0]] = fields[1]
	}
	return scenes, patches
}

// TestCorrectedScenes checks oracle/CORRECTED_SCENES against the goldens: an
// upstream scene has a native golden exactly when the list names it, the
// two goldens differ, and the patch named for it is a native one. That the
// scene changes through that patch takes a build without it, which
// make -C oracle verify does.
func TestCorrectedScenes(t *testing.T) {
	upstream := setOf(append(keys(goldenScenes), transitionKeys(goldenTransitionScenes)...))
	nativePatches, err := filepath.Glob(filepath.Join("oracle", "patches", "*-native-*.patch"))
	if err != nil {
		t.Fatal(err)
	}
	listed, patches := correctedScenes(t)
	for _, scene := range listed {
		if !upstream[scene] {
			t.Errorf("%s is listed but is not an upstream scene", scene)
		}
		if patch := patches[scene]; !slices.Contains(nativePatches, filepath.Join("oracle", patch)) {
			t.Errorf("%s names %s, which is not a native patch", scene, patch)
		}
		verbatim, err := os.ReadFile(filepath.Join("testdata", scene+".golden.json"))
		if err != nil {
			t.Fatal(err)
		}
		native, err := os.ReadFile(filepath.Join("testdata", scene+nativeGoldenSuffix+".golden.json"))
		if err != nil {
			t.Errorf("%s is listed but has no native golden: %v", scene, err)
		} else if bytes.Equal(verbatim, native) {
			t.Errorf("%s has a native golden equal to its upstream golden", scene)
		}
	}
	_, corrected := listGoldenFiles(t)
	slices.Sort(listed)
	slices.Sort(corrected)
	checkParity(t, "oracle/CORRECTED_SCENES", listed, "native goldens", corrected)
}

func keys(m map[string]func(*Context)) []string {
	return slices.Collect(maps.Keys(m))
}

func transitionKeys(m map[string]func(*Context) RenderCommandArray) []string {
	return slices.Collect(maps.Keys(m))
}

func splitNonEmpty(s string) []string {
	out := []string{}
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func checkParity(t *testing.T, aName string, a []string, bName string, b []string) {
	t.Helper()
	aSet := setOf(a)
	bSet := setOf(b)
	for _, name := range a {
		if !bSet[name] {
			t.Errorf("%s has %q but %s does not", aName, name, bName)
		}
	}
	for _, name := range b {
		if !aSet[name] {
			t.Errorf("%s has %q but %s does not", bName, name, aName)
		}
	}
}

func setOf(names []string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// The C scenes include pointer/capture assertions as well as render output.
// Run them, rather than only reading their committed render snapshots.
func TestClipScopesLiveOracle(t *testing.T) {
	_, available := oracleList(t, "oracle")
	if !available {
		return
	}
	for name := range extensionScenes {
		if !strings.HasPrefix(name, "ext_clip_scopes_") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			data := runOracleScene(t, "oracle", name)
			var got goldenArray
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			want, err := loadGolden(name)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("C reference for %s no longer reproduces its golden", name)
			}
		})
	}
}
