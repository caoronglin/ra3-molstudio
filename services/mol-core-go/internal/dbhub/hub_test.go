package dbhub

import (
	"strings"
	"testing"
)

func TestRegistryAndURLBuilder(t *testing.T) {
	reg := Registry()
	if len(reg) != 8 {
		t.Fatalf("expected 8 integrated databases, got %d", len(reg))
	}
	cases := []struct {
		db, q, wantSub string
	}{
		{"uniprot", "Q1W5S8", "rest.uniprot.org/uniprotkb/Q1W5S8.json"},
		{"afdb", "Q1W5S8", "alphafold.ebi.ac.uk/api/prediction/Q1W5S8"},
		{"pdb", "5dxl", "data.rcsb.org/rest/v1/core/entry/5DXL"},
		{"interpro", "Q1W5S8", "ebi.ac.uk/interpro/api/entry/interpro/protein/uniprot/Q1W5S8/"},
		{"string", "Q1W5S8", "string-db.org/api/json/interaction_partners"},
		{"pubchem", "trehalose-6-phosphate", "pubchem.ncbi.nlm.nih.gov/rest/pug/compound/name/trehalose-6-phosphate"},
		{"esmfold", "MRKLANKK", "api.esmatlas.com/foldSequence/v1/pdb/"},
		{"kegg", "ramosa3", "rest.kegg.jp/find/genes/ramosa3"},
	}
	for _, tc := range cases {
		_, u, err := BuildTargetURL(tc.db, tc.q)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", tc.db, err)
		}
		if !strings.Contains(u, tc.wantSub) {
			t.Fatalf("for %s expected %q in %q", tc.db, tc.wantSub, u)
		}
	}
}
