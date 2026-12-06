package qc

import "testing"

func TestBiophysAndContacts(t *testing.T) {
	p := ComputeSequenceProps("MRKLANKKDDEEFF")
	if p.Length != 14 || p.MolecularWtDa <= 1000 {
		t.Fatalf("unexpected sequence props: %+v", p)
	}
	cs := ComputeContactSummary([]CA{
		{ResSeq: 1, X: 0, Y: 0, Z: 0},
		{ResSeq: 2, X: 3.8, Y: 0, Z: 0},
		{ResSeq: 3, X: 10.5, Y: 0, Z: 0},
	})
	if cs.Contacts8A != 2 || cs.Contacts12A != 3 {
		t.Fatalf("unexpected contact summary: %+v", cs)
	}
}
