package main

import (
	"path/filepath"
	"testing"
)

// Added to kill mutants that survived `gremlins unleash` (issue #8).

func TestAuditGateOnCleanTree(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, ".glossary.yml", avoidUser)
	put(t, dir, "a.go", "// the practitioner\n")
	if err := runCmd(auditCmd(), dir, "--gate"); err != nil {
		t.Errorf("audit --gate with no findings must succeed, got %v", err)
	}
}

func TestPathArgDefaultsToCwd(t *testing.T) {
	if got := pathArg(nil); got != "." {
		t.Errorf("pathArg(nil) = %q, want \".\"", got)
	}
	if got := pathArg([]string{"src"}); got != "src" {
		t.Errorf("pathArg([src]) = %q, want \"src\"", got)
	}
}

func TestExplicitGlossaryLoadError(t *testing.T) {
	dir := t.TempDir()
	if _, err := run(dir, runOpts{glossary: filepath.Join(dir, "missing.yml")}); err == nil {
		t.Error("an unreadable --glossary must be an error, not a scan with no terms")
	}
}
