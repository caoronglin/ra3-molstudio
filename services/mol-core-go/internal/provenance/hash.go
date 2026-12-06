package provenance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// SnapshotPayload DeSci 科研可复现快照载荷（兼容 Ant Design Web3 钱包签名存证）
type SnapshotPayload struct {
	StructureID string            `json:"structureId"`
	PMLScript   string            `json:"pmlScript"`
	Metrics     map[string]string `json:"metrics"`
	Timestamp   string            `json:"timestamp"`
}

// SnapshotReceipt 存证回执
type SnapshotReceipt struct {
	SHA256    string          `json:"sha256"`
	Algorithm string          `json:"algorithm"`
	Payload   SnapshotPayload `json:"payload"`
}

func CreateSnapshot(structureID, pml string, metrics map[string]string) (*SnapshotReceipt, error) {
	payload := SnapshotPayload{
		StructureID: structureID,
		PMLScript:   pml,
		Metrics:     metrics,
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return &SnapshotReceipt{
		SHA256:    "0x" + hex.EncodeToString(sum[:]),
		Algorithm: "SHA-256",
		Payload:   payload,
	}, nil
}
