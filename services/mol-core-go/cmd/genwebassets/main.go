//go:build ignore

// Command genwebassets generates deterministic, Go-authored offline decision
// and structure-audit snapshots for the browser. Run explicitly:
//
//	go run ./cmd/genwebassets/main.go -root ../..
//
// The ignore build tag keeps this developer command out of "go test ./...".
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ra3-molstudio/services/mol-core-go/internal/decision"
	"ra3-molstudio/services/mol-core-go/internal/geom"
	"ra3-molstudio/services/mol-core-go/internal/parser"
	"ra3-molstudio/services/mol-core-go/internal/qc"
	"ra3-molstudio/services/mol-core-go/internal/version"
)

type vectorInput struct {
	Mutation      string  `json:"mutation"`
	BurialCN10    int     `json:"burialCn10"`
	PocketDistAng float64 `json:"pocketDistAng"`
	Conservation  float64 `json:"conservation"`
	InIDR         bool    `json:"inIdr"`
	InNLS         bool    `json:"inNls"`
	PLDDT         float64 `json:"plddt"`
}

type vector struct {
	ID            string          `json:"id"`
	Tags          []string        `json:"tags,omitempty"`
	Input         vectorInput     `json:"input"`
	InputSHA256   string          `json:"inputSha256"`
	Expected      json.RawMessage `json:"expected,omitempty"`
	ExpectedError string          `json:"expectedError,omitempty"`
}

type vectorFile struct {
	SchemaVersion string   `json:"schemaVersion"`
	Source        string   `json:"source"`
	Version       string   `json:"backendVersion"`
	Tolerance     float64  `json:"tolerance"`
	Count         int      `json:"count"`
	Vectors       []vector `json:"vectors"`
}

type decisionEntry struct {
	Input       vectorInput               `json:"input"`
	InputSHA256 string                    `json:"inputSha256"`
	Output      decision.MutationDecision `json:"output"`
}

type referenceStructure struct {
	ID  string      `json:"id"`
	Seq string      `json:"seq"`
	CA  [][]float64 `json:"ca"`
}

type offlineSnapshot struct {
	SchemaVersion    string                      `json:"schemaVersion"`
	BackendVersion   string                      `json:"backendVersion"`
	SealedAt         string                      `json:"sealedAt"`
	SourcePDBsha256  string                      `json:"sourcePdbSha256"`
	BioAudit         qc.BioAuditReport           `json:"bioAudit"`
	Druggability     qc.PocketDruggabilityReport `json:"druggability"`
	DetectedPockets  []qc.DetectedPocket         `json:"detectedPockets,omitempty"`
	SequenceProps    qc.SeqProps                 `json:"sequenceProps"`
	ContactSummary   qc.ContactSummary           `json:"contactSummary"`
	Identity         geom.SuperposeMetrics       `json:"identity"`
	Superpose5DXL    *geom.SuperposeMetrics      `json:"superpose5DXL,omitempty"`
	Reference5DXL    *referenceStructure         `json:"reference5DXL,omitempty"`
	PocketCenter     [3]float64                  `json:"pocketCenter"`
	PocketRadiusAng  float64                     `json:"pocketRadiusAng"`
	ConservationNote string                      `json:"conservationNote"`
}

func main() {
	root := flag.String("root", "../..", "repository root relative to the Go module working directory")
	sealedAt := flag.String("sealed-at", "2026-12-14T00:00:00Z", "deterministic release snapshot seal timestamp")
	flag.Parse()

	pdbPath := filepath.Join(*root, "services/mol-core-go/internal/apiserver/data/AF-Q1W5S8.pdb")
	pdbRaw, err := os.ReadFile(pdbPath)
	must(err)
	st, err := parser.ParseAuto("AF-Q1W5S8-F1", strings.NewReader(string(pdbRaw)))
	must(err)

	entries := map[string]decisionEntry{}
	vectors := make([]vector, 0, 120)
	curated := curatedMutations(*root)
	curatedSet := map[string]bool{}
	for _, code := range curated {
		curatedSet[code] = true
	}

	for pos := 1; pos <= 361; pos++ {
		site := decision.ZmRA3RealProfile[pos]
		for _, mtRune := range decision.BLOSUMOrderForWeb() {
			mt := byte(mtRune)
			code := fmt.Sprintf("%c%d%c", site.AA, pos, mt)
			out, err := decision.EvaluateZmRA3Mutation(code)
			must(err)
			in := vectorInput{
				Mutation: code, BurialCN10: site.CN10, PocketDistAng: site.PocketDistAng,
				Conservation: site.Conservation, InIDR: pos <= 95,
				InNLS: pos >= 350 && pos <= 356, PLDDT: site.PLDDT,
			}
			digest := hashInput(in)
			entries[code] = decisionEntry{Input: in, InputSHA256: digest, Output: out}
			if curatedSet[code] || pos == 1 || pos == 361 {
				expected, err := json.Marshal(out)
				must(err)
				vectors = append(vectors, vector{ID: code, Tags: tagsFor(pos), Input: in, InputSHA256: digest, Expected: expected})
			}
		}
	}
	for _, code := range []string{"", "D11", "X110E", "D11Z", "D0E", "D362E", "A110E", "D110Eextra", "D-1E"} {
		_, err := decision.EvaluateZmRA3Mutation(code)
		if err == nil {
			panic("expected invalid mutation to fail: " + code)
		}
		in := vectorInput{Mutation: code}
		vectors = append(vectors, vector{ID: "invalid:" + code, Input: in, InputSHA256: hashInput(in), ExpectedError: err.Error()})
	}
	sort.Slice(vectors, func(i, j int) bool { return vectors[i].ID < vectors[j].ID })
	vf := vectorFile{
		SchemaVersion: "1.0.0", Source: "decision.EvaluateZmRA3Mutation", Version: version.String,
		Tolerance: 1e-6, Count: len(vectors), Vectors: vectors,
	}
	writeJSON(filepath.Join(*root, "services/mol-core-go/testdata/decision_vectors.json"), vf)

	decisionJSON := []byte(mustJSON(entries))
	var gzBuf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
	must(err)
	_, err = gz.Write(decisionJSON)
	must(err)
	must(gz.Close())
	decisionJS := "window.MOLSTUDIO_DECISION_SNAPSHOT_GZIP = " + mustJSON(base64.StdEncoding.EncodeToString(gzBuf.Bytes())) + ";\n" +
		"window.MOLSTUDIO_DECISION_META = " + mustJSON(map[string]any{
		"function": "decision.EvaluateZmRA3Mutation", "version": version.String,
		"sealedAt": *sealedAt, "entries": len(entries), "inputHashAlgorithm": "sha256(canonical JSON vector input)",
		"conservation": decision.ZmRA3ConservationSource,
	}) + ";\n"
	must(os.WriteFile(filepath.Join(*root, "web/decision_snapshot.js"), []byte(decisionJS), 0o644))

	residues := geom.ExtractCAResidues(st.Atoms)
	ca := make([]qc.CA, len(residues))
	resNames := make([]string, len(residues))
	resSeqs := make([]int, len(residues))
	for i, r := range residues {
		ca[i] = qc.CA{ResSeq: r.ResSeq, X: r.Coord[0], Y: r.Coord[1], Z: r.Coord[2]}
		resNames[i] = aa1To3(r.AA)
		resSeqs[i] = r.ResSeq
	}
	t6pRaw, err := os.ReadFile(filepath.Join(*root, "services/mol-core-go/internal/decision/testdata/T6P_legacy_ref.pdb"))
	must(err)
	lig, err := parser.ParsePDB("T6P", strings.NewReader(string(t6pRaw)))
	must(err)
	cx, cy, cz := 0.0, 0.0, 0.0
	for _, a := range lig.Atoms {
		cx += a.X
		cy += a.Y
		cz += a.Z
	}
	nLig := float64(len(lig.Atoms))
	cx, cy, cz = cx/nLig, cy/nLig, cz/nLig
	center := [3]float64{math.Round(cx*100) / 100, math.Round(cy*100) / 100, math.Round(cz*100) / 100}
	drug := qc.AnalyzeDruggability(ca, resNames, center, 11.5)
	identity, err := geom.SuperposeResidues(residues, residues)
	must(err)
	snap := offlineSnapshot{
		SchemaVersion: "1.0.0", BackendVersion: version.String, SealedAt: *sealedAt,
		SourcePDBsha256: hashBytes(pdbRaw), BioAudit: qc.RunBioAudit(string(pdbRaw)),
		Druggability: drug, DetectedPockets: qc.DetectPockets(ca, resNames, resSeqs, 3), SequenceProps: qc.ComputeSequenceProps(decision.ZmRA3Sequence),
		ContactSummary: qc.ComputeContactSummary(ca), PocketCenter: center,
		PocketRadiusAng: 11.5, ConservationNote: decision.ZmRA3ConservationSource,
		Identity: identity,
	}
	if x5Raw, err := os.ReadFile(filepath.Join(*root, "services/mol-core-go/testdata/5DXL.pdb")); err == nil {
		x5, err := parser.ParseAuto("5DXL", strings.NewReader(string(x5Raw)))
		must(err)
		xr := geom.ExtractCAResidues(x5.Atoms)
		m, err := geom.SuperposeResidues(residues, xr)
		must(err)
		snap.Superpose5DXL = &m
		seqBytes := make([]byte, len(xr))
		coords := make([][]float64, len(xr))
		for i, r := range xr {
			seqBytes[i] = r.AA
			coords[i] = []float64{r.Coord[0], r.Coord[1], r.Coord[2]}
		}
		snap.Reference5DXL = &referenceStructure{ID: "5DXL", Seq: string(seqBytes), CA: coords}
	}
	must(os.WriteFile(filepath.Join(*root, "web/offline_snapshot.js"), []byte("window.MOLSTUDIO_OFFLINE_SNAPSHOT = "+mustJSON(snap)+";\n"), 0o644))
	fmt.Printf("generated %d decision entries, %d parity vectors, offline audit snapshot\n", len(entries), len(vectors))
}

func curatedMutations(root string) []string {
	var out []string
	seen := map[string]bool{}
	for _, path := range []string{
		"datasets/zmra3_mutation_benchmark_dev22.json",
		"datasets/zmra3_mutation_benchmark_dev30.json",
		"datasets/zmra3_holdout_v1.json",
	} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			panic(err)
		}
		var doc struct {
			Records []struct {
				Mutation string `json:"mutation"`
			} `json:"records"`
		}
		must(json.Unmarshal(raw, &doc))
		for _, r := range doc.Records {
			if !seen[r.Mutation] {
				seen[r.Mutation] = true
				out = append(out, r.Mutation)
			}
		}
	}
	return out
}

func tagsFor(pos int) []string {
	var tags []string
	if pos <= 95 {
		tags = append(tags, "IDR")
	}
	if pos >= 350 && pos <= 356 {
		tags = append(tags, "NLS")
	}
	if (pos >= 108 && pos <= 112) || pos == 146 || pos == 278 || pos == 304 || pos == 308 {
		tags = append(tags, "catalytic")
	}
	if pos == 1 || pos == 361 {
		tags = append(tags, "sequence-boundary")
	}
	return tags
}

func hashInput(in vectorInput) string {
	raw, err := json.Marshal(in)
	must(err)
	return hashBytes(raw)
}

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "0x" + hex.EncodeToString(sum[:])
}

func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	must(err)
	return string(raw)
}

func writeJSON(path string, v any) {
	raw, err := json.MarshalIndent(v, "", "  ")
	must(err)
	raw = append(raw, '\n')
	must(os.WriteFile(path, raw, 0o644))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func aa1To3(aa byte) string {
	m := map[byte]string{'A': "ALA", 'R': "ARG", 'N': "ASN", 'D': "ASP", 'C': "CYS", 'Q': "GLN", 'E': "GLU", 'G': "GLY", 'H': "HIS", 'I': "ILE", 'L': "LEU", 'K': "LYS", 'M': "MET", 'F': "PHE", 'P': "PRO", 'S': "SER", 'T': "THR", 'W': "TRP", 'Y': "TYR", 'V': "VAL"}
	return m[aa]
}
