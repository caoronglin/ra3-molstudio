package pymol

import (
	"strings"
	"testing"
)

func TestPyMOLCompileAndExport(t *testing.T) {
	script := "fetch Q1W5S8, type=afdb; select motif1, resi 108-112; color magenta, motif1; show sticks, motif1; zoom motif1"
	actions, err := Compile(script)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if len(actions) != 5 || actions[0].Op != "FETCH" || actions[2].Op != "SET_COLOR" {
		t.Fatalf("unexpected compiled actions: %+v", actions)
	}
	pml := ExportPML(SceneExportRequest{
		StructureID: "AF-Q1W5S8-F1",
		BgColor:     "white",
		ShowCartoon: true,
		Highlights:  map[string]string{"resi 108-112": "magenta"},
		LigandName:  "T6P",
	})
	if !strings.Contains(pml, "distance hbonds") || !strings.Contains(pml, "color magenta, resi 108-112") {
		t.Fatalf("ExportPML missing expected lines:\n%s", pml)
	}
}
