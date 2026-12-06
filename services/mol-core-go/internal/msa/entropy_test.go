package msa

import (
	"os"
	"testing"
)

func TestComputeConservationRealClustalO(t *testing.T) {
	// Test against our real ZmRA3 ClustalO MSA file if present, plus synthetic check
	syn := ">s1\nACDE\n>s2\nACDF\n>s3\nACDG\n"
	res := ComputeConservation(syn)
	if res.NumSequences != 3 || res.AlignmentLen != 4 {
		t.Fatalf("unexpected dims: %+v", res)
	}
	if res.Columns[0].Conservation != 1.0 {
		t.Fatalf("expected 1.0 for fully conserved column, got %v", res.Columns[0].Conservation)
	}
	if res.Columns[3].Conservation >= res.Columns[0].Conservation {
		t.Fatalf("variable column should have lower conservation: %+v", res.Columns)
	}

	realPath := "/working_dir/c_58d5ac46ff7c6a07/artifacts/file_generation/ttl=63d/intermediate/clustalo_aln.fasta"
	if data, err := os.ReadFile(realPath); err == nil {
		realRes := ComputeConservation(string(data))
		if realRes.NumSequences < 5 || realRes.AlignmentLen < 300 {
			t.Fatalf("unexpected real MSA result: seqs=%d len=%d", realRes.NumSequences, realRes.AlignmentLen)
		}
		t.Logf("Verified real ClustalO MSA: %d seqs, %d cols, meanCons=%.3f", realRes.NumSequences, realRes.AlignmentLen, realRes.MeanCons)
	}
}
