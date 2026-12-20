package barkerr

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
)

func TestBarkErrorWrapped(t *testing.T) {
	ctx := NotInRepoCtx{Cwd: "/x", Barkfile: ".bark/bark.pkl"}
	err := fmt.Errorf("context: %w", NotInRepo(ctx).Because(fs.ErrNotExist))

	var be BarkError
	if !errors.As(err, &be) || be.Code() != "NOT_IN_REPO" {
		t.Fatalf("want a NOT_IN_REPO, got %v", err)
	}
	if be.Error() != ctx.Message() {
		t.Errorf("Error() = %q, want the context's Message", be.Error())
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Error("cause not reachable through errors.Is")
	}
	js, _ := be.(barkError[NotInRepoCtx]).MarshalJSON()
	if want := `{"code":"NOT_IN_REPO","ctx":{"cwd":"/x","barkfile":".bark/bark.pkl"}}`; string(js) != want {
		t.Errorf("JSON got  %s\nwant %s", js, want)
	}
}
