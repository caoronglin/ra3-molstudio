package parser

import (
	"strings"
	"testing"
)

const samplePDB = `ATOM      1  N   ASP A 108       1.000   2.000   3.000  1.00 94.50           N
ATOM      2  CA  ASP A 108       2.100   2.400   3.500  1.00 95.20           C
ATOM      3  OD1 ASP A 108       3.000   2.500   4.000  1.00 96.00           O
ATOM      4  CA  ASP A 110       5.200   4.100   4.200  1.00 93.80           C
HETATM    5  O1  T6P A 501       5.400   2.600   4.100  1.00 40.00           O
`

const sampleCIF = `data_Q1W5S8
loop_
_atom_site.group_PDB
_atom_site.id
_atom_site.type_symbol
_atom_site.label_atom_id
_atom_site.label_comp_id
_atom_site.label_asym_id
_atom_site.label_seq_id
_atom_site.Cartn_x
_atom_site.Cartn_y
_atom_site.Cartn_z
_atom_site.B_iso_or_equiv
ATOM 1 N N ASP A 108 1.000 2.000 3.000 94.50
ATOM 2 C CA ASP A 108 2.100 2.400 3.500 95.20
`

func TestParsePDBAndMMCIF(t *testing.T) {
	st, err := ParseAuto("Q1W5S8", strings.NewReader(samplePDB))
	if err != nil {
		t.Fatalf("ParseAuto PDB failed: %v", err)
	}
	if st.AtomCount != 5 || st.ResidueCount != 2 || st.LigandCount != 1 {
		t.Fatalf("unexpected counts: atoms=%d res=%d lig=%d", st.AtomCount, st.ResidueCount, st.LigandCount)
	}
	if st.MeanPLDDT < 94.0 || st.MeanPLDDT > 95.0 {
		t.Fatalf("unexpected MeanPLDDT: %.2f", st.MeanPLDDT)
	}

	cif, err := ParseAuto("Q1W5S8_CIF", strings.NewReader(sampleCIF))
	if err != nil {
		t.Fatalf("ParseAuto mmCIF failed: %v", err)
	}
	if cif.Format != "mmCIF" || cif.AtomCount != 2 {
		t.Fatalf("unexpected mmCIF result: %+v", cif)
	}
}
