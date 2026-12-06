package workspace

import "testing"

func TestOIDCProjectStoreCRUDAndPrivacy(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	proj, err := st.CreateProject("oidc_alice", "ZmRA3_S68D_CRISPR", "N-term IDR editing", "private")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	if _, err := st.AddItem("oidc_alice", proj.ID, "mutation", "S68D", "Decouple=93.9", ""); err != nil {
		t.Fatalf("AddItem failed: %v", err)
	}
	if _, err := st.ListItems("oidc_bob", proj.ID); err == nil {
		t.Fatalf("expected private project isolation for different OIDC sub")
	}
	items, err := st.ListItems("oidc_alice", proj.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 item for owner, got %d err=%v", len(items), err)
	}
}
