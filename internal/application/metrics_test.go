package application

import (
	"context"
	"io"
	"reflect"
	"testing"
	"time"
)

func TestMetricsParse(t *testing.T) {
	got, err := parseMetrics(`os "Linux Demo"
cpu 10 0 5 70 5 2 3 5
cpu0 1 2 3 4
net eth0 120 1 2 3 4 5 6 7 340 0
io nvme0n1 20 41
load 0.2 1 2
MemTotal: 1024
SwapTotal: 0
disk 21 42
tcp 0
tw invalid
MemAvailable: -4
uptime NaN`)
	want := map[string]any{
		"os": "Linux Demo", "cpu": []uint64{100, 75},
		"cores": map[string][]uint64{"0": {10, 4}},
		"net":   map[string][]uint64{"eth0": {120, 340}},
		"io":    map[string][]uint64{"nvme0n1": {20, 41}},
		"load":  []float64{0.2, 1, 2}, "disk": []uint64{21, 42},
		"MemTotal": uint64(1024), "SwapTotal": uint64(0), "tcp": uint64(0),
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%#v %v", got, err)
	}
	if _, err := parseMetrics("cpu bad\nload Inf 0 0\ndisk 2 1"); err == nil {
		t.Fatal("invalid sample accepted")
	}
}

func TestMetricsLimits(t *testing.T) {
	a := new(Application)
	a.sessions.Store("container", &session{shared: true})
	for _, id := range []string{"missing", "container"} {
		if _, err := a.Metrics(id); err == nil {
			t.Fatal(id)
		}
	}
	s := new(session)
	release := make(chan struct{})
	defer close(release)
	blocked := func(context.Context, io.Writer, io.Writer) error { <-release; return nil }
	if _, err := a.collectMetrics(s, 10*time.Millisecond, blocked); err == nil || err.Error() != "监控采集超时" {
		t.Fatal(err)
	}
	if _, err := a.collectMetrics(s, time.Second, blocked); err == nil || err.Error() != "上次采集尚未结束" {
		t.Fatal(err)
	}
	_, err := a.collectMetrics(new(session), time.Second, func(_ context.Context, out, stderr io.Writer) error {
		_, err := out.Write(make([]byte, (512<<10)+1))
		return err
	})
	if err == nil || err.Error() != "监控数据超出限制" {
		t.Fatal(err)
	}
}
