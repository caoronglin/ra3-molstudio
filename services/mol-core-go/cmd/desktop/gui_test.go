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
	if os.Getenv("MOLSTUDIO_WRITE_PREVIEW") == "1" {
		outPath := filepath.Join("..", "..", "..", "..", "mygo_gui_preview.png")
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("create preview: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("png encode failed: %v", err)
		}
		t.Logf("wrote UI preview to %s", outPath)
	}
}

func TestDesktopTargetURLRouting(t *testing.T) {
	projects, err := workspace.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := NewDesktopApp(projects, "http://127.0.0.1:12345")
	if got := app.targetURL("/api/v1/health"); got != "http://127.0.0.1:12345/api/v1/health" {
		t.Fatalf("local absolute path URL: %s", got)
	}
	if got := app.targetURL("scene-catalytic"); got != "http://127.0.0.1:12345/#scene-catalytic" {
		t.Fatalf("local hash URL: %s", got)
	}
	app.useRemote = true
	app.remoteURL = "https://example.org/"
	if got := app.targetURL("/docs"); got != "https://example.org/docs" {
		t.Fatalf("remote URL: %s", got)
	}
}
