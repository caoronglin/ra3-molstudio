package pymol

import (
	"strings"
	"testing"
)

func TestChimeraXDualSyntaxAndExportCXC(t *testing.T) {
	script := "open 5DXL; lighting soft; graphics silhouettes true; set bgColor white; hbonds; view"
	actions, err := Compile(script)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if len(actions) != 6 {
		t.Fatalf("expected 6 actions, got %d", len(actions))
	}
	if actions[0].Op != "FETCH" || actions[1].Op != "SET_LIGHTING" || actions[2].Op != "SET_SILHOUETTES" || actions[3].Op != "SET_BG" || actions[4].Op != "TOGGLE_HBONDS" || actions[5].Op != "CAMERA_ZOOM" {
		t.Fatalf("unexpected compiled ops: %+v", actions)
	}

	cxc := ExportCXC(SceneExportRequest{
		StructureID: "AF-Q1W5S8-F1",
		BgColor:     "white",
		Lighting:    "soft",
		Silhouettes: true,
		ShowCartoon: true,
		ShowHBonds:  true,
		Highlights:  map[string]string{"#1:108-112": "red"},
	})
	for _, want := range []string{"open AF-Q1W5S8-F1", "lighting soft", "graphics silhouettes true", "hbonds reveal true"} {
		if !strings.Contains(cxc, want) {
			t.Fatalf("ExportCXC missing %q in:\n%s", want, cxc)
		}
	}
}
