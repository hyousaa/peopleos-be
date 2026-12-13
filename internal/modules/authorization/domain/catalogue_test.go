package domain

import "testing"

func TestCatalogueShape(t *testing.T) {
	catalogue := Catalogue()
	if len(catalogue) != 35 {
		t.Fatalf("catalogue size = %d", len(catalogue))
	}
	for i := 1; i < len(catalogue); i++ {
		if catalogue[i-1].Key >= catalogue[i].Key {
			t.Fatalf("catalogue not sorted at %d: %q then %q", i, catalogue[i-1].Key, catalogue[i].Key)
		}
	}
	keys := map[string]bool{}
	for _, p := range catalogue {
		keys[p.Key] = true
	}
	if !keys["role:create"] || !keys["employee:change-status"] {
		t.Fatal("expected granular permissions missing")
	}
	if keys["role:manage"] {
		t.Fatal("unseeded permission present in catalogue")
	}
	if !keys["organisation:read"] {
		t.Fatal("organisation:read must be seeded by migration 0008")
	}
}
