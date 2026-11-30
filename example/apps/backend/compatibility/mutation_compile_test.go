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
