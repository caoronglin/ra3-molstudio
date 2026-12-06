package decision

import "testing"

func TestComputeDMSMatrix(t *testing.T) {
	// Test C-terminal NLS + HAD boundary window (335..356)
	res := ComputeDMSMatrix(335, 356)
	expectedCells := (356 - 335 + 1) * 20
	if res.TotalCells != expectedCells {
		t.Fatalf("expected %d DMS cells, got %d", expectedCells, res.TotalCells)
	}
	if len(res.TopPareto) == 0 {
		t.Fatalf("expected non-empty Pareto frontier candidates in NLS window 350..356")
	}
	// Verify A335T is high folding risk while K351A is low folding risk
	var foundA335T, foundK351A bool
	for _, c := range res.Cells {
		if c.Mutation == "A335T" {
			foundA335T = true
			if c.FoldRisk < 70 {
				t.Fatalf("expected A335T high FoldRisk, got %.2f", c.FoldRisk)
			}
		}
		if c.Mutation == "K351A" {
			foundK351A = true
			if c.FoldRisk > 25 {
				t.Fatalf("expected K351A low FoldRisk, got %.2f", c.FoldRisk)
			}
		}
	}
	if !foundA335T || !foundK351A {
		t.Fatalf("missing benchmark mutations A335T=%v K351A=%v", foundA335T, foundK351A)
	}
}
