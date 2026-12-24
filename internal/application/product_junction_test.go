package application

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProductRejectsDirectoryJunction(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	link := filepath.Join(root, "junction")
	command := exec.Command("cmd.exe", "/c", "mklink", "/J", link, outside)
	if output, err := command.CombinedOutput(); err != nil {
		t.Skipf("cannot create junction: %s", output)
	}
	if err := productSafeDirectory(link); err == nil {
		t.Fatal("junction accepted as profile directory")
	}
}
