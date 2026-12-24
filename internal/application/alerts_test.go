package application

import (
	"strings"
	"testing"
)

func TestAlertFailures(t *testing.T) {
	for _, tc := range []struct{ kind, input, want string }{
		{"docker", "ok Exited (0) yesterday\napi Exited (137) 1 minute ago", "api (137)"},
		{"systemd", "api@1.service\njob.service\n", "api@1.service,job.service"},
		{"systemd", "", ""},
	} {
		got, err := alertFailures(tc.kind, []byte(tc.input))
		if err != nil || got == nil || strings.Join(got, ",") != tc.want {
			t.Fatalf("%s: %v %v", tc.kind, got, err)
		}
	}
	for _, kind := range []string{"docker", "systemd"} {
		if _, err := alertFailures(kind, []byte("invalid output")); err == nil {
			t.Fatal("invalid output interpreted as recovery")
		}
	}
	items, err := alertFailures("systemd", []byte(strings.Repeat("x.service\n", 80)))
	if err != nil || len(items) != 50 {
		t.Fatal(len(items), err)
	}
}

func TestAlertBoundaries(t *testing.T) {
	if alertBody("\r\n服务\x00\u202e异常 ") != "服务 异常" || len([]rune(alertBody(strings.Repeat("中", 300)))) != 240 {
		t.Fatal("invalid notification body")
	}
	var app Application
	if _, err := app.AlertCheck("unused", "other"); err == nil {
		t.Fatal("unknown probe accepted")
	}
}
