package application

import (
	"os"
	"path/filepath"
)

func productUsesReleaseData(exe string) bool {
	return productProductionBuild && filepath.Base(exe) == "ServerBox.exe"
}

func ProductDevelopment() bool {
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	return !productUsesReleaseData(exe)
}

func ProductDataDirName() string {
	if ProductDevelopment() {
		return "ServerBox-dev"
	}
	return "ServerBox"
}
