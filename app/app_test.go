package app

import "testing"

func TestShouldAutoMigrate(t *testing.T) {
	t.Setenv("GRADIOL_SKIP_AUTOMIGRATE", "")
	if !shouldAutoMigrate() {
		t.Fatal("default must keep the existing AutoMigrate behaviour")
	}

	t.Setenv("GRADIOL_SKIP_AUTOMIGRATE", "1")
	if shouldAutoMigrate() {
		t.Fatal("GRADIOL_SKIP_AUTOMIGRATE=1 must skip AutoMigrate")
	}

	t.Setenv("GRADIOL_SKIP_AUTOMIGRATE", "true")
	if !shouldAutoMigrate() {
		t.Fatal("only the exact value 1 is an opt-out")
	}
}
