//go:build ignore

// Command build assembles the self-contained workbench from web/template.html,
// committed vendor JavaScript, and Go-generated offline snapshots. It uses no
// Node runtime and is idempotent: identical inputs produce identical files.
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type manifest struct {
	Version      string            `json:"version"`
	OutputSHA256 string            `json:"outputSha256"`
	OutputBytes  int               `json:"outputBytes"`
	Inputs       map[string]string `json:"inputSha256"`
	Outputs      []string          `json:"outputs"`
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	read := func(rel string) []byte {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			fatal(err)
		}
		return raw
	}
	version := strings.TrimSpace(string(read("services/mol-core-go/internal/version/VERSION")))
	template := string(read("web/template.html"))
	inputs := map[string]string{}

	vendor := func(rel, placeholder string) {
		raw := read(rel)
		inputs[rel] = sha(raw)
		// Vendor code is inlined. Escaping the two slashes keeps equivalent JS
		// strings while ensuring the published HTML contains no literal URL.
		js := strings.ReplaceAll(string(raw), "https://", `https:\/\/`)
		template = strings.ReplaceAll(template, placeholder, "<script>\n"+js+"\n</script>")
	}
	vendor("web/vendor/tailwind.min.js", "<!--VENDOR_TAILWIND-->")
	vendor("web/vendor/three.min.js", "<!--VENDOR_THREE-->")
	vendor("web/vendor/lucide.min.js", "<!--VENDOR_LUCIDE-->")

	// Brand assets (single source: assets/brand/) are inlined as data URIs so
	// every single-source HTML output stays self-contained, including the
	// server and desktop embedded copies.
	brandData := func(rel, mime string) string {
		raw := read(rel)
		inputs[rel] = sha(raw)
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
	}
	faviconData := brandData("assets/brand/favicon.ico", "image/x-icon")
	appleTouchData := brandData("assets/brand/apple-touch-icon.png", "image/png")
	template = strings.ReplaceAll(template, "<!--BRAND_FAVICON-->", faviconData)
	template = strings.ReplaceAll(template, "<!--BRAND_APPLE_TOUCH-->", appleTouchData)

	for rel, placeholder := range map[string]string{
		"web/decision_snapshot.js": "<!--DECISION_SNAPSHOT-->",
		"web/offline_snapshot.js":  "<!--OFFLINE_SNAPSHOT-->",
	} {
		raw := read(rel)
		inputs[rel] = sha(raw)
		template = strings.ReplaceAll(template, placeholder, "<script>\n"+string(raw)+"\n</script>")
	}
	inputs["web/template.html"] = sha(read("web/template.html"))
	template = strings.ReplaceAll(template, "__VERSION__", version)
	// Defence in depth: no literal external HTTPS URL may survive in output.
	template = strings.ReplaceAll(template, "https://", `https:\/\/`)

	if regexp.MustCompile(`<script[^>]+src=`).MatchString(template) {
		fatal(fmt.Errorf("external <script src=> remains in built HTML"))
	}
	if regexp.MustCompile(`(?i)(unpkg\.com|cdnjs\.cloudflare\.com|cdn\.tailwindcss\.com)`).MatchString(template) {
		fatal(fmt.Errorf("CDN reference remains in built HTML"))
	}

	outputs := []string{
		"web/index.html",
		"services/mol-core-go/cmd/server/web/index.html",
		"services/mol-core-go/cmd/desktop/web/index.html",
		"docs/index.html",
	}
	sum := sha256.Sum256([]byte(template))
	for _, rel := range outputs {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(path, []byte(template), 0o644); err != nil {
			fatal(err)
		}
	}
	// The standalone documentation page remains a separate existing page;
	// publish it alongside the single-source workbench on Pages.
	docsPage := strings.ReplaceAll(string(read("services/mol-core-go/internal/apiserver/data/docs.html")), "__VERSION__", version)
	docsPage = strings.ReplaceAll(docsPage, "<!--BRAND_FAVICON-->", faviconData)
	docsPage = strings.ReplaceAll(docsPage, "<!--BRAND_APPLE_TOUCH-->", appleTouchData)
	if err := os.WriteFile(filepath.Join(root, "docs/docs.html"), []byte(docsPage), 0o644); err != nil {
		fatal(err)
	}

	m := manifest{
		Version: version, OutputSHA256: hex.EncodeToString(sum[:]), OutputBytes: len(template),
		Inputs: inputs, Outputs: outputs,
	}
	raw, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(root, "web/build_manifest.json"), append(raw, '\n'), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("web build %s: %d bytes, sha256=%s, %d identical outputs\n", version, len(template), m.OutputSHA256, len(outputs))
}

func sha(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "web build:", err)
	os.Exit(1)
}
