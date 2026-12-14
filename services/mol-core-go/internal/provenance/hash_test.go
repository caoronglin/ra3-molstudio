package provenance

import "testing"

func TestSnapshotHashExcludesTimestampAndDetectsTampering(t *testing.T) {
	m1 := map[string]string{"rmsd": "0.00", "tm": "1.00"}
	r1, err := CreateSnapshot("S1", "show cartoon", m1)
	if err != nil {
		t.Fatal(err)
	}
	m2 := map[string]string{"tm": "1.00", "rmsd": "0.00"}
	r2, err := CreateSnapshot("S1", "show cartoon", m2)
	if err != nil {
		t.Fatal(err)
	}
	if r1.SHA256 != r2.SHA256 {
		t.Fatalf("canonical map order changed hash: %s != %s", r1.SHA256, r2.SHA256)
	}
	ok, recomputed, err := VerifySnapshot(r1.Inputs, r1.SHA256)
	if err != nil || !ok || recomputed == "" {
		t.Fatalf("verify original failed: ok=%v err=%v", ok, err)
	}
	tampered := r1.Inputs
	tampered.Metrics = map[string]string{"rmsd": "9.99", "tm": "1.00"}
	ok, _, err = VerifySnapshot(tampered, r1.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("tampered metric unexpectedly verified")
	}
	tampered = r1.Inputs
	tampered.PMLScript = "delete all"
	if ok, _, _ = VerifySnapshot(tampered, r1.SHA256); ok {
		t.Fatal("tampered PML unexpectedly verified")
	}
	if ok, _, _ = VerifySnapshot(SnapshotInputs{}, "not-a-digest"); ok {
		t.Fatal("malformed digest should not verify")
	}
}

func TestVerifyReceipt(t *testing.T) {
	r, err := CreateSnapshot("s", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	ok, _, err := VerifyReceipt(*r)
	if err != nil || !ok {
		t.Fatalf("VerifyReceipt: %v %v", ok, err)
	}
}
