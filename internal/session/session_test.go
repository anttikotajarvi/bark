package session

import (
	"context"
	"os/exec"
	"testing"
)

// Needs pkl on PATH; reads the repo's example data repo.
func TestOpenExample(t *testing.T) {
	if _, err := exec.LookPath("pkl"); err != nil {
		t.Skip("pkl not on PATH")
	}
	ctx := context.Background()
	s, err := Open(ctx, "../../../example")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bf, err := s.Barkfile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if bf.Graph == nil || len(bf.Files) == 0 || bf.Hooks["FetchProduct"].Timeout.Value == 0 {
		t.Errorf("barkfile looks empty: %+v", bf)
	}
}
