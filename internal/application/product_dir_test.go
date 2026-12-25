package application

import "testing"

func TestProductDataDirName(t *testing.T) {
	if productUsesReleaseData(`C:\Program Files\ServerBox\ServerBox.exe`) != productProductionBuild {
		t.Fatal("release executable")
	}
	if productUsesReleaseData(`C:\build\ServerBox-1.9.3.exe`) {
		t.Fatal("local build executable")
	}
	if productUsesReleaseData(`C:\Temp\go-build123\serverbox.exe`) {
		t.Fatal("go run executable")
	}
	if productUsesReleaseData(`C:\build\application.test.exe`) {
		t.Fatal("test executable")
	}
	name := ProductDataDirName()
	if ProductDevelopment() {
		if name != "ServerBox-dev" {
			t.Fatal(name)
		}
		return
	}
	if name != "ServerBox" {
		t.Fatal(name)
	}
}
