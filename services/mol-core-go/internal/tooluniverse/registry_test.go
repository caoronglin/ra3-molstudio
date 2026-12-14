package tooluniverse

import (
	"testing"
)

const sampleMiniPDB = `ATOM      1  CA  ASP A 108       1.000   2.000   3.000  1.00 94.50           C
ATOM      2  CA  TYR A 109       4.800   2.100   3.200  1.00 93.20           C
ATOM      3  CA  ASP A 110       8.600   2.400   3.100  1.00 95.10           C
ATOM      4  CA  GLY A 111      12.400   2.200   2.900  1.00 92.80           C
END
`

func TestListToolsCountAndFilter(t *testing.T) {
	all := ListTools("")
	if len(all) != 12 {
		t.Fatalf("expected 12 ToolUniverse structural_biology_tools, got %d", len(all))
	}
	filtered := ListTools("freesasa")
	if len(filtered) != 1 || filtered[0].Name != "get_freesasa_info" {
		t.Fatalf("expected get_freesasa_info, got %+v", filtered)
	}
}

func TestInvokeAllStructuralBiologyTools(t *testing.T) {
	for _, spec := range ListTools("") {
		res, err := Invoke(spec.Name, map[string]any{"include_examples": true, "mutation": "D110E"}, sampleMiniPDB)
		if err != nil {
			t.Fatalf("Invoke(%s) failed: %v", spec.Name, err)
		}
		if res.Status != "proxy-ok" || res.Tool.Name != spec.Name || res.Tool.LiveExecutable || res.Tool.ExecutionMode != "proxy" {
			t.Fatalf("unexpected result for %s: %+v", spec.Name, res)
		}
		if res.PythonSnippet == "" || res.NativeSummary == "" {
			t.Fatalf("missing snippet or summary for %s", spec.Name)
		}
	}
}
