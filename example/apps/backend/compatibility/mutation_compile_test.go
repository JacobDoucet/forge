package compatibility

import (
	"os/exec"
	"strings"
	"testing"
)

func TestMutationCompileTimeSafety(t *testing.T) {
	// testdata is excluded from go test ./... by design. The fixture must
	// fail for the intended API violations, not because generation failed.
	cmd := exec.Command("go","test","-run","^$","./testdata/mutation_compile_fail")
	output,err := cmd.CombinedOutput()
	if err==nil {t.Fatal("invalid mutation requests compiled")}
	got:=string(output)
	for _,want:=range []string{
		"cannot use mutation.New",
		"cannot use userfields.Field_FirstName().Eq",
		"cannot use user_api.MutationRequest",
		"cannot use 123",
		".Increment undefined",
		".Set undefined",
		".Unset undefined",
		".AppendOriginal undefined",
		"cannot use struct{}{}",
	}{
		if !strings.Contains(got,want){t.Errorf("missing compiler diagnostic %q:\n%s",want,got)}
	}
}

func TestAuthorityMutationCompileTimeSafety(t *testing.T) {
	cmd := exec.Command("go", "test", "-run", "^$", "./testdata/authority_compile_fail")
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("invalid authority mutation requests compiled")
	}
	got := string(output)
	if n := strings.Count(got, "cannot use mutation.New"); n < 2 {
		t.Errorf("want ordinary/authority operation mixing rejected twice, got %d:\n%s", n, got)
	}
	for _, want := range []string{
		".Set undefined",
		"undefined: task_api.AsAuthorityMutationClient",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing compiler diagnostic %q:\n%s", want, got)
		}
	}
}
