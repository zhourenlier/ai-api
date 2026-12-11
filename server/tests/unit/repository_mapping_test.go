package unit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Compile the unchanged pure mapping sources with centralized fixtures in a
// temporary directory. No production test files or internal-package imports are needed.
func TestRepositoryMappings(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	temporary := t.TempDir()
	sources := map[string]string{
		"mapping.go":      filepath.Join(root, "services/admin/internal/repository/mapping.go"),
		"errors.go":       filepath.Join(root, "services/admin/internal/repository/errors.go"),
		"mapping_test.go": filepath.Join(root, "tests/fixtures/repository_mapping_test.go.txt"),
	}
	args := []string{"test"}
	for _, name := range []string{"mapping.go", "errors.go", "mapping_test.go"} {
		content, err := os.ReadFile(sources[name])
		if err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(temporary, name)
		if err := os.WriteFile(destination, content, 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, destination)
	}
	command := exec.Command("go", args...)
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("mapping checks: %v\n%s", err, output)
	}
}
