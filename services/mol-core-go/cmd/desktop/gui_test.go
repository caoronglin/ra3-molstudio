package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

func TestMyGoNativeUIRender(t *testing.T) {
	projects, err := workspace.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	app := NewDesktopApp(projects, "http://127.0.0.1:18896")
	img := ui.Render(app.View, 940, 620, 1.0)
	if img == nil || img.Bounds().Dx() != 940 || img.Bounds().Dy() != 620 {
		t.Fatalf("unexpected rendered image bounds: %v", img)
	}
	outPath := filepath.Join("..", "..", "..", "..", "mygo_gui_preview.png")
	if f, err := os.Create(outPath); err == nil {
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("png encode failed: %v", err)
		}
		t.Logf("Rendered genuine MyGo v9.0 Native UI frame to %s (%dx%d)", outPath, img.Bounds().Dx(), img.Bounds().Dy())
	}
}
