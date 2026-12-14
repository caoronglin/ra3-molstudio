package workspace

import "testing"

func TestStoreListSwitchAndItemAuthorization(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projects, active := s.ListForUser("alice")
	if len(projects) == 0 || active == "" {
		t.Fatalf("public seed not listed: %+v active=%q", projects, active)
	}
	p, err := s.CreateProject("alice", "Alice private", "", "private")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SwitchProject("bob", p.ID); err == nil {
		t.Fatal("bob must not switch to Alice's private project")
	}
	if _, err := s.ListItems("bob", p.ID); err == nil {
		t.Fatal("bob must not list Alice's private items")
	}
	if _, err := s.AddItem("bob", p.ID, "note", "x", "", ""); err == nil {
		t.Fatal("bob must not add to Alice's private project")
	}
	if _, err := s.SwitchProject("alice", "missing"); err == nil {
		t.Fatal("missing project should fail")
	}
	if _, err := s.SwitchProject("alice", p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddItem("alice", p.ID, "note", "title", "summary", "{}"); err != nil {
		t.Fatal(err)
	}
	items, err := s.ListItems("alice", p.ID)
	if err != nil || len(items) != 1 || items[0].CreatedBy != "alice" {
		t.Fatalf("unexpected items: %+v err=%v", items, err)
	}
	if _, err := s.CreateProject("alice", "  ", "", ""); err == nil {
		t.Fatal("empty project name must fail")
	}
	if _, err := s.ListItems("alice", "missing"); err == nil {
		t.Fatal("missing project items should fail")
	}
	if _, err := s.AddItem("alice", "missing", "note", "x", "", ""); err == nil {
		t.Fatal("add to missing project should fail")
	}
}
