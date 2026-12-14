package decision

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

type webVectorInput struct {
	Mutation      string  `json:"mutation"`
	BurialCN10    int     `json:"burialCn10"`
	PocketDistAng float64 `json:"pocketDistAng"`
	Conservation  float64 `json:"conservation"`
	InIDR         bool    `json:"inIdr"`
	InNLS         bool    `json:"inNls"`
	PLDDT         float64 `json:"plddt"`
}

type webVector struct {
	ID            string          `json:"id"`
	Tags          []string        `json:"tags"`
	Input         webVectorInput  `json:"input"`
	InputSHA256   string          `json:"inputSha256"`
	Expected      json.RawMessage `json:"expected"`
	ExpectedError string          `json:"expectedError"`
}

type webVectorFile struct {
	Count   int         `json:"count"`
	Vectors []webVector `json:"vectors"`
}

func TestDecisionVectorsGoAndGeneratedJavaScriptMatch(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/decision_vectors.json")
	if err != nil {
		t.Fatalf("read decision vectors: %v", err)
	}
	var vf webVectorFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		t.Fatal(err)
	}
	if vf.Count != len(vf.Vectors) {
		t.Fatalf("vector count mismatch: header %d actual %d", vf.Count, len(vf.Vectors))
	}
	valid, invalid := 0, 0
	tagSet := map[string]bool{}
	for _, v := range vf.Vectors {
		inRaw, _ := json.Marshal(v.Input)
		sum := sha256.Sum256(inRaw)
		wantHash := "0x" + hex.EncodeToString(sum[:])
		if v.InputSHA256 != wantHash {
			t.Fatalf("%s input hash mismatch: got %s want %s", v.ID, v.InputSHA256, wantHash)
		}
		if v.ExpectedError != "" {
			_, err := EvaluateZmRA3Mutation(v.Input.Mutation)
			if err == nil {
				t.Fatalf("%s expected error %q, got success", v.ID, v.ExpectedError)
			}
			invalid++
			continue
		}
		out, err := EvaluateZmRA3Mutation(v.Input.Mutation)
		if err != nil {
			t.Fatalf("%s: %v", v.ID, err)
		}
		actual, _ := json.Marshal(out)
		var expectedAny, actualAny any
		_ = json.Unmarshal(v.Expected, &expectedAny)
		_ = json.Unmarshal(actual, &actualAny)
		if !reflect.DeepEqual(expectedAny, actualAny) {
			t.Fatalf("%s output mismatch:\nexpected %s\nactual   %s", v.ID, v.Expected, actual)
		}
		valid++
		for _, tag := range v.Tags {
			tagSet[tag] = true
		}
	}
	if valid < 60 {
		t.Fatalf("need >=60 valid decision vectors, got %d", valid)
	}
	if invalid < 5 {
		t.Fatalf("need invalid-input vectors, got %d", invalid)
	}
	for _, required := range []string{"IDR", "NLS", "catalytic", "sequence-boundary"} {
		if !tagSet[required] {
			t.Fatalf("decision vectors missing required tag %q", required)
		}
	}

	jsRaw, err := os.ReadFile("../../../../web/decision_snapshot.js")
	if err != nil {
		t.Fatalf("read generated JS decision snapshot: %v", err)
	}
	js := string(jsRaw)
	const prefix = "window.MOLSTUDIO_DECISION_SNAPSHOT_GZIP = "
	start := strings.Index(js, prefix)
	if start < 0 {
		t.Fatal("decision snapshot prefix missing")
	}
	start += len(prefix)
	end := strings.Index(js[start:], ";\n")
	if end < 0 {
		t.Fatal("decision snapshot terminator missing")
	}
	var encoded string
	if err := json.Unmarshal([]byte(js[start:start+end]), &encoded); err != nil {
		t.Fatalf("decode base64 JS string: %v", err)
	}
	compressed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	decisionJSON, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]struct {
		InputSHA256 string           `json:"inputSha256"`
		Output      MutationDecision `json:"output"`
	}
	if err := json.Unmarshal(decisionJSON, &entries); err != nil {
		t.Fatalf("parse JS snapshot JSON: %v", err)
	}
	if len(entries) < 6000 {
		t.Fatalf("expected full ZmRA3 mutation table, got %d entries", len(entries))
	}
	for _, v := range vf.Vectors {
		if v.ExpectedError != "" {
			continue
		}
		entry, ok := entries[v.Input.Mutation]
		if !ok {
			t.Fatalf("JS snapshot missing %s", v.Input.Mutation)
		}
		if entry.InputSHA256 != v.InputSHA256 {
			t.Fatalf("JS input hash mismatch for %s", v.Input.Mutation)
		}
		actual, _ := json.Marshal(entry.Output)
		var expectedAny, actualAny any
		_ = json.Unmarshal(v.Expected, &expectedAny)
		_ = json.Unmarshal(actual, &actualAny)
		if !reflect.DeepEqual(expectedAny, actualAny) {
			t.Fatalf("JS snapshot output mismatch for %s", v.Input.Mutation)
		}
	}
	t.Logf("decision parity: %d valid vectors, %d invalid vectors, %d generated JS entries", valid, invalid, len(entries))
}
