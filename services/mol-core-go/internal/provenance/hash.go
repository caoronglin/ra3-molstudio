package provenance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

const canonicalSchemaVersion = 1

// SnapshotInputs is the deterministic part of a DeSci snapshot. It deliberately
// excludes wall-clock time and signature metadata.
type SnapshotInputs struct {
	StructureID string            `json:"structureId"`
	PMLScript   string            `json:"pmlScript"`
	Metrics     map[string]string `json:"metrics"`
}

// SnapshotPayload is retained as an alias for source compatibility. Timestamp
// is not part of this deterministic payload.
type SnapshotPayload = SnapshotInputs

// SnapshotReceipt is the receipt returned to callers. ComputedAt is explicitly
// outside the hash; Measurements duplicates Metrics as an independent
// top-level field for audit consumers.
type SnapshotReceipt struct {
	SHA256        string            `json:"sha256"`
	Algorithm     string            `json:"algorithm"`
	CanonicalJSON string            `json:"canonicalJson"`
	ComputedAt    string            `json:"computedAt"`
	Timestamp     string            `json:"timestamp"`
	Inputs        SnapshotInputs    `json:"inputs"`
	Measurements  map[string]string `json:"measurements"`
	Payload       SnapshotInputs    `json:"payload"`
}

type canonicalEnvelope struct {
	SchemaVersion int               `json:"schemaVersion"`
	StructureID   string            `json:"structureId"`
	PMLScript     string            `json:"pmlScript"`
	Metrics       map[string]string `json:"metrics"`
}

func normalizeInputs(in SnapshotInputs) SnapshotInputs {
	if in.Metrics == nil {
		in.Metrics = map[string]string{}
	}
	return in
}

// CanonicalJSON returns the exact bytes that are hashed. encoding/json sorts
// map keys, so semantically identical metric maps produce identical bytes.
func CanonicalJSON(in SnapshotInputs) ([]byte, error) {
	in = normalizeInputs(in)
	return json.Marshal(canonicalEnvelope{
		SchemaVersion: canonicalSchemaVersion,
		StructureID:   in.StructureID,
		PMLScript:     in.PMLScript,
		Metrics:       in.Metrics,
	})
}

// InputSHA256 returns the lowercase hex digest (without 0x) of canonical input.
func InputSHA256(in SnapshotInputs) (string, error) {
	raw, err := CanonicalJSON(in)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// CreateSnapshot hashes only canonical inputs. Two calls with identical inputs
// necessarily return the same SHA256 even though ComputedAt differs.
func CreateSnapshot(structureID, pml string, metrics map[string]string) (*SnapshotReceipt, error) {
	in := normalizeInputs(SnapshotInputs{StructureID: structureID, PMLScript: pml, Metrics: metrics})
	raw, err := CanonicalJSON(in)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	now := time.Now().UTC().Format(time.RFC3339)
	measurements := make(map[string]string, len(in.Metrics))
	for k, v := range in.Metrics {
		measurements[k] = v
	}
	digest := "0x" + hex.EncodeToString(sum[:])
	return &SnapshotReceipt{
		SHA256:        digest,
		Algorithm:     "SHA-256",
		CanonicalJSON: string(raw),
		ComputedAt:    now,
		Timestamp:     now,
		Inputs:        in,
		Measurements:  measurements,
		Payload:       in,
	}, nil
}

func normalizeDigest(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimPrefix(s, "0x")
	return s
}

// VerifySnapshot recomputes the input digest and compares it to expected.
func VerifySnapshot(in SnapshotInputs, expected string) (bool, string, error) {
	actual, err := InputSHA256(in)
	if err != nil {
		return false, "", err
	}
	return hmacEqualHex(actual, normalizeDigest(expected)), "0x" + actual, nil
}

// VerifyReceipt verifies the embedded inputs against the receipt digest.
func VerifyReceipt(rec SnapshotReceipt) (bool, string, error) {
	return VerifySnapshot(rec.Inputs, rec.SHA256)
}

func hmacEqualHex(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
