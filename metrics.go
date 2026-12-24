package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Keep the command independent of both session IDs and server-provided strings.
const metricsProbe = `export LC_ALL=C
{
[ "$(uname -s)" = Linux ] || exit 1
printf 'kernel '; uname -rm
printf 'host '; uname -n
date '+clock %Y-%m-%d %H:%M:%S %Z %z'
id -un | awk 'NR==1 {print "account",$0}'
ip -o addr show scope global | awk 'NR<=24 {printf "%s%s %s", NR==1 ? "addresses " : ", ", $2,$4} END {print ""}'
awk '/^PRETTY_NAME=/{sub(/^PRETTY_NAME=/, ""); print "os", $0; exit}' /etc/os-release
awk -F ': ' '/^(model name|Hardware|Processor)[[:space:]]*:/{print "model",$2;exit}' /proc/cpuinfo
awk '{print "uptime",$1}' /proc/uptime
awk '{print "load",$1,$2,$3}' /proc/loadavg
awk '/^cpu[0-9]* /{print $1,$2,$3,$4,$5,$6,$7,$8,$9}' /proc/stat
awk '/^(MemTotal|MemAvailable|MemFree|Buffers|Cached|SwapTotal|SwapFree):/{print $1,$2}' /proc/meminfo
awk -F: 'NR>2 {gsub(/ /,"",$1); if ($1!="lo") print "net",$1,$2}' /proc/net/dev
awk '/^Tcp:/ {for(i=2;i<=NF;i++) if ($i=="CurrEstab") col=i; if(col && $2 ~ /^[0-9]+$/) print "tcp",$col}' /proc/net/snmp
awk '/^TCP:/{for(i=2;i<NF;i++) if($i=="tw") print "tw",$(i+1)}' /proc/net/sockstat
awk '$3 ~ /^(sd[a-z]+|vd[a-z]+|xvd[a-z]+|hd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+|dasd[a-z]+)$/ {print "io",$3,$6,$10}' /proc/diskstats
df -Pk / | awk 'NR==2 {print "disk",$3,$2}'
} 2>/dev/null`

var metricsBusy sync.Map

func (a *App) Metrics(id string) (map[string]any, error) {
	v, _ := a.sessions.Load(id)
	s, _ := v.(*session)
	if s == nil || s.shared || s.ended.Load() || s.client == nil {
		return nil, errors.New("主机会话未连接")
	}
	return collectMetrics(s, 4*time.Second, func(ctx context.Context, stdout, stderr *dockerBuffer) error {
		ch, err := s.client.NewSession()
		if err != nil {
			return err
		}
		defer ch.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		stop := context.AfterFunc(ctx, func() { _ = ch.Close() })
		defer stop()
		ch.Stdout, ch.Stderr = stdout, stderr
		return ch.Run(metricsProbe)
	})
}

func collectMetrics(s *session, timeout time.Duration, run func(context.Context, *dockerBuffer, *dockerBuffer) error) (map[string]any, error) {
	// SSH channel creation cannot be cancelled without disconnecting the terminal.
	// Retain the slot until it returns, even after the caller times out.
	if _, busy := metricsBusy.LoadOrStore(s, true); busy {
		return nil, errors.New("上次采集尚未结束")
	}
	deadline, stop := context.WithTimeout(context.Background(), timeout)
	defer stop()
	ctx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)
	out := &dockerBuffer{limit: 512 << 10, cancel: cancel}
	stderr := &dockerBuffer{limit: 4096, cancel: cancel}
	done := make(chan error, 1)
	go func() {
		err := run(ctx, out, stderr)
		metricsBusy.Delete(s)
		done <- err
	}()
	select {
	case err := <-done:
		if ctx.Err() == nil {
			if err != nil {
				return nil, errors.New("无法读取 Linux 状态")
			}
			return parseMetrics(out.data.String())
		}
	case <-ctx.Done():
	}
	if context.Cause(ctx) == dockerOverflow {
		return nil, errors.New("监控数据超出限制")
	}
	return nil, errors.New("监控采集超时")
}

func metricNumbers(fields []string) []uint64 {
	values := make([]uint64, len(fields))
	for i, f := range fields {
		n, err := strconv.ParseUint(f, 10, 53)
		if err != nil {
			return nil
		}
		values[i] = n
	}
	return values
}

func parseMetrics(text string) (map[string]any, error) {
	result := map[string]any{}
	groups := map[string]map[string][]uint64{"cores": {}, "net": {}, "io": {}}
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		key := f[0]
		switch key {
		case "host", "kernel", "model", "os", "clock", "account", "addresses":
			if len(line) <= 512 {
				result[key] = strings.Trim(strings.Join(f[1:], " "), `"'`)
			}
		case "load", "uptime":
			var values []float64
			for _, field := range f[1:] {
				if n, err := strconv.ParseFloat(field, 64); err == nil && n >= 0 && n < 1e12 {
					values = append(values, n)
				}
			}
			if key == "load" && len(values) == 3 {
				result[key] = values
			} else if key == "uptime" && len(values) == 1 {
				result[key] = values[0]
			}
		case "MemTotal:", "MemAvailable:", "MemFree:", "Buffers:", "Cached:", "SwapTotal:", "SwapFree:", "tcp", "tw":
			if v := metricNumbers(f[1:]); len(v) == 1 {
				result[strings.TrimSuffix(key, ":")] = v[0]
			}
		case "disk":
			if v := metricNumbers(f[1:]); len(v) == 2 && v[0] <= v[1] {
				result[key] = v
			}
		case "net", "io":
			index := 3
			if key == "net" {
				index = 10
			}
			if len(f) > index && len(f[1]) <= 64 && len(groups[key]) < 1024 {
				if v := metricNumbers([]string{f[2], f[index]}); v != nil {
					groups[key][f[1]] = v
				}
			}
		default:
			if !strings.HasPrefix(key, "cpu") || len(f) < 5 || len(f) > 9 {
				continue
			}
			v := metricNumbers(f[1:])
			if v == nil {
				continue
			}
			var total uint64
			for _, n := range v {
				total += n
			}
			idle := v[3]
			if len(v) > 4 {
				idle += v[4]
			}
			if key == "cpu" {
				result[key] = []uint64{total, idle}
			} else if i, err := strconv.ParseUint(key[3:], 10, 16); err == nil && i < 4096 {
				groups["cores"][key[3:]] = []uint64{total, idle}
			}
		}
	}
	for k, g := range groups {
		if len(g) > 0 {
			result[k] = g
		}
	}
	if len(result) == 0 {
		return nil, errors.New("未获取到 Linux 指标")
	}
	return result, nil
}
