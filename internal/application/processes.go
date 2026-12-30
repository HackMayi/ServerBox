package application

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"serverbox/internal/remote"
	"strconv"
	"strings"
	"time"
)

type ProcessInfo struct {
	PID, PPID, UID, RSS, Seconds int
	CPU, Memory                  float64
	User, State, Name, Start     string
	Protected                    bool
}

type ProcessDetail struct {
	Exe, Cwd, Cgroup        string
	Threads, Nice, Priority int
	FD, VSZ, Swap           int
}

type ListeningPort struct {
	Protocol, Address, Host, State string
	Port, Recv, Send               int
	Owners                         []PortOwner
}

type PortOwner struct {
	Name string
	PID  int
}

// Field 22 follows the final ')' in stat by 20 fields. Never interpolate comm into shell code.
const processList = `export LC_ALL=C
set -f
ps -eww -o pid=,ppid=,uid=,user:32=,pcpu=,pmem=,rss=,etimes=,stat=,comm= | while read -r pid rest; do
  case "$pid" in ''|*[!0-9]*) continue;; esac
  start=0
  if IFS= read -r stat 2>/dev/null < "/proc/$pid/stat"; then
    set -- ${stat##*) }
    start=${20:-0}
  fi
  printf '%s %s %s\n' "$pid" "$start" "$rest"
done`

const portList = `LC_ALL=C ss -H -lntup`

// Pin the task before checking its identity. A plain kill(pid) would reopen a PID reuse race.
const processSignal = `python3 -IS -c '
import os, sys, signal, base64
pid, start, uid, ppid, name, sig = sys.argv[1:]
pid = int(pid)
if not hasattr(os, "pidfd_open") or not hasattr(signal, "pidfd_send_signal"):
    sys.exit("unsupported")
def stat(p):
    data = open("/proc/%d/stat" % p, "rb").read(8192)
    comm, fields = data.rsplit(b") ", 1)
    return comm.split(b"(", 1)[1], fields.split()
try:
    fd = os.pidfd_open(pid)
    comm, fields = stat(pid)
    if fields[19].decode() != start or fields[1].decode() != ppid or comm != base64.b64decode(name) or os.stat("/proc/%d" % pid).st_uid != int(uid):
        sys.exit("changed")
    if pid <= 2 or fields[1] == b"2" or int(fields[6]) & 0x200000 or fields[0] in (b"Z", b"X"):
        sys.exit("protected")
    exe = os.path.basename(os.readlink("/proc/%d/exe" % pid)).split(" (deleted)")[0]
    if any(n.lower().startswith(("sshd", "dropbear", "systemd", "init", "kthreadd", "login", "agetty")) for n in (exe, os.fsdecode(comm))):
        sys.exit("protected")
    parent = os.getpid()
    for _ in range(128):
        if parent == pid: sys.exit("protected")
        if parent <= 1: break
        parent = int(stat(parent)[1][1])
    else: sys.exit("protected")
    signal.pidfd_send_signal(fd, {"TERM": signal.SIGTERM, "KILL": signal.SIGKILL}[sig])
except PermissionError: sys.exit("denied")
except (FileNotFoundError, ProcessLookupError): sys.exit("changed")
except OSError: sys.exit("unsupported")
' `

var (
	processLimit    = errors.New("进程或端口数据超过上限")
	processFormat   = errors.New("无法解析数据，请检查 Linux 的 ps 和 ss 版本")
	processOwners   = regexp.MustCompile(`\("([^"]*)",pid=([0-9]+),fd=`)
	processCritical = regexp.MustCompile(`(?i)^(sshd|dropbear|systemd|init|kthreadd|login|agetty)`)
)

func processFailure(stderr string) error {
	switch strings.TrimSpace(stderr) {
	case "changed":
		return errors.New("进程已退出或身份变化，已取消操作，请刷新")
	case "protected":
		return errors.New("关键进程或当前会话受保护")
	case "denied":
		return errors.New("当前用户无权操作该进程")
	case "unsupported":
		return errors.New("安全发送信号需要 Python 3.9+ 和支持 pidfd 的 Linux 内核")
	}
	return errors.New("命令失败，请检查连接、权限和远端工具（ps、ss，发送信号需 Python 3.9+）")
}

func (a *Application) processRun(id, command string) ([]byte, error) {
	a.initialize()
	v, _ := a.sessions.Load(id)
	s, _ := v.(*session)
	if id == "" || s == nil || s.client == nil || s.ended.Load() {
		return nil, errors.New("SSH 会话未连接")
	}
	ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
	defer stop()
	busy := errors.New("请求繁忙，请稍后刷新")
	result := remote.Run(ctx, remote.Options{StdoutLimit: 2 << 20, StderrLimit: 16 << 10, Overflow: processLimit, Slots: a.processSlots, Busy: busy}, func(ctx context.Context, out, stderr io.Writer) error {
		return remote.Execute(ctx, s.client, command, out, stderr, func() bool { return !s.ended.Load() }, 0, nil)
	})
	if result.Cause == processLimit {
		return nil, processLimit
	}
	if result.Cause != nil {
		return nil, errors.New("请求超时，操作结果未知，请刷新核对")
	}
	if result.Err == busy {
		return nil, busy
	}
	if result.Err != nil || len(result.Stderr) != 0 {
		return nil, processFailure(string(result.Stderr))
	}
	return result.Stdout, nil
}

func processNumber(s string, max int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > max || strconv.Itoa(n) != s {
		return 0, processFormat
	}
	return n, nil
}

const maxProcessID = 4194304

func protectedProcess(p ProcessInfo) bool {
	return p.PID <= 2 || p.PPID == 0 || p.PPID == 2 || p.Start == "0" || p.State == "" || strings.ContainsAny(p.State, "ZX") || processCritical.MatchString(p.Name)
}

func parseProcesses(data []byte) ([]ProcessInfo, error) {
	rows := []ProcessInfo{}
	for line := range bytes.Lines(data) {
		if len(rows) >= 5000 || len(line) > 4096 {
			return nil, processLimit
		}
		f := strings.Fields(string(line))
		if len(f) < 11 {
			return nil, processFormat
		}
		p := ProcessInfo{Start: f[1], User: f[4], State: f[9], Name: strings.Join(f[10:], " ")}
		for i, dst := range map[int]*int{0: &p.PID, 2: &p.PPID, 3: &p.UID, 7: &p.RSS, 8: &p.Seconds} {
			n, err := processNumber(f[i], 1<<53-1)
			if err != nil {
				return nil, err
			}
			*dst = n
		}
		if p.PID < 1 || p.PID > maxProcessID || p.PPID > maxProcessID {
			return nil, processFormat
		}
		if _, err := processNumber(p.Start, 1<<53-1); err != nil {
			return nil, err
		}
		for i, dst := range map[int]*float64{5: &p.CPU, 6: &p.Memory} {
			n, err := strconv.ParseFloat(f[i], 64)
			if err != nil || !(n >= 0 && n <= 1e9) {
				return nil, processFormat
			}
			*dst = n
		}
		p.Protected = protectedProcess(p)
		rows = append(rows, p)
	}
	if len(rows) == 0 {
		return nil, processFormat
	}
	return rows, nil
}

func parsePorts(data []byte) ([]ListeningPort, error) {
	rows := []ListeningPort{}
	for line := range bytes.Lines(data) {
		if len(rows) >= 5000 || len(line) > 32768 {
			return nil, processLimit
		}
		f := strings.Fields(string(line))
		if len(f) == 0 {
			continue
		}
		if len(f) < 6 || !((f[0] == "tcp" && f[1] == "LISTEN") || (f[0] == "udp" && f[1] == "UNCONN")) {
			return nil, processFormat
		}
		i := strings.LastIndexByte(f[4], ':')
		if i <= 0 {
			return nil, processFormat
		}
		p := ListeningPort{Protocol: strings.ToUpper(f[0]), State: f[1], Address: f[4][:i], Owners: []PortOwner{}}
		for index, dst := range []*int{&p.Recv, &p.Send} {
			n, err := processNumber(f[index+2], 1<<53-1)
			if err != nil {
				return nil, err
			}
			*dst = n
		}
		port, err := processNumber(f[4][i+1:], 65535)
		if err != nil || port == 0 {
			return nil, processFormat
		}
		p.Port = port
		host, _, _ := strings.Cut(p.Address, "%")
		host = strings.Trim(host, "[]")
		switch host {
		case "*", "0.0.0.0":
			p.Host = "127.0.0.1"
		case "::":
			p.Host = "::1"
		default:
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return nil, processFormat
			}
			if !ip.IsLinkLocalUnicast() && !ip.IsMulticast() {
				p.Host = ip.String()
			}
		}
		seen := map[int]bool{}
		for _, m := range processOwners.FindAllStringSubmatch(string(line), -1) {
			pid, err := processNumber(m[2], maxProcessID)
			if err != nil || pid == 0 || seen[pid] {
				continue
			}
			seen[pid] = true
			p.Owners = append(p.Owners, PortOwner{m[1], pid})
		}
		rows = append(rows, p)
	}
	return rows, nil
}

func (a *Application) ListProcesses(id string) ([]ProcessInfo, error) {
	data, err := a.processRun(id, processList)
	if err != nil {
		return nil, err
	}
	return parseProcesses(data)
}

func parseProcessDetail(data []byte) (ProcessDetail, error) {
	d := ProcessDetail{FD: -1, VSZ: -1, Swap: -1}
	seen := map[string]bool{}
	for line := range bytes.Lines(data) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		key, value, ok := strings.Cut(string(line), "=")
		if !ok || seen[key] {
			return ProcessDetail{}, processFormat
		}
		seen[key] = true
		switch key {
		case "exe", "cwd", "cgroup":
			if len(value) > 4096 || strings.ContainsRune(value, 0) {
				return ProcessDetail{}, processFormat
			}
			switch key {
			case "exe":
				d.Exe = value
			case "cwd":
				d.Cwd = value
			default:
				d.Cgroup = value
			}
		case "threads", "nice", "priority", "fd", "vsz", "swap":
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return ProcessDetail{}, processFormat
			}
			switch key {
			case "threads":
				if n < 0 || n > 1_000_000 {
					return ProcessDetail{}, processFormat
				}
				d.Threads = n
			case "nice":
				if n < -100 || n > 100 {
					return ProcessDetail{}, processFormat
				}
				d.Nice = n
			case "priority":
				if n < -100 || n > 200 {
					return ProcessDetail{}, processFormat
				}
				d.Priority = n
			case "fd":
				if n < -1 || n > 1_000_000 {
					return ProcessDetail{}, processFormat
				}
				d.FD = n
			case "vsz":
				if n < -1 {
					return ProcessDetail{}, processFormat
				}
				d.VSZ = n
			default:
				if n < -1 {
					return ProcessDetail{}, processFormat
				}
				d.Swap = n
			}
		default:
			return ProcessDetail{}, processFormat
		}
	}
	for _, key := range []string{"exe", "cwd", "cgroup", "threads", "nice", "priority", "fd", "vsz", "swap"} {
		if !seen[key] {
			return ProcessDetail{}, processFormat
		}
	}
	return d, nil
}

func (a *Application) ProcessDetail(id string, pid int, stamp string) (ProcessDetail, error) {
	start, err := processNumber(stamp, 1<<53-1)
	if err != nil || start < 1 || pid < 1 || pid > maxProcessID {
		return ProcessDetail{}, processFormat
	}
	cmd := fmt.Sprintf(`set -f
cd /proc/%d || exit 1
IFS= read -r stat < stat || exit 1
set -- ${stat##*) }
[ "${20}" = "%d" ] || exit 1
exe=; cwd=; cgroup=; threads=${18:-0}; nice=${17:-0}; priority=${16:-0}; fd=-1; vsz=-1; swap=-1
exe=$(readlink exe 2>/dev/null || true)
cwd=$(readlink cwd 2>/dev/null || true)
if [ -r cgroup ]; then
  while IFS= read -r line; do
    cgroup=${line#*:}
    cgroup=${cgroup#*:}
  done < cgroup
fi
if [ -r fd ] && [ -x fd ]; then fd=$(ls -1A fd 2>/dev/null | wc -l) || fd=-1; fi
if [ -r status ]; then
  while read -r key val _; do
    case "$key" in
      VmSize:) vsz=$val ;;
      VmSwap:) swap=$val ;;
    esac
  done < status
  [ -n "$vsz" ] || vsz=-1
  [ -n "$swap" ] || swap=-1
fi
printf 'exe=%%s\ncwd=%%s\ncgroup=%%s\nthreads=%%s\nnice=%%s\npriority=%%s\nfd=%%s\nvsz=%%s\nswap=%%s\n' "$exe" "$cwd" "$cgroup" "$threads" "$nice" "$priority" "$fd" "$vsz" "$swap"`, pid, start)
	data, err := a.processRun(id, cmd)
	if err != nil {
		return ProcessDetail{}, err
	}
	return parseProcessDetail(data)
}

func (a *Application) ProcessArgs(id string, pid int, stamp string) (string, error) {
	start, err := processNumber(stamp, 1<<53-1)
	if err != nil || start < 1 || pid < 1 || pid > maxProcessID {
		return "", processFormat
	}
	cmd := fmt.Sprintf(`set -f
cd /proc/%d || exit 1
IFS= read -r stat < stat || exit 1
set -- ${stat##*) }
[ "${20}" = "%d" ] || exit 1
[ -r cmdline ] || exit 1
tr '\000' ' ' < cmdline | head -c 65537`, pid, start)
	data, err := a.processRun(id, cmd)
	if err != nil {
		return "", err
	}
	if len(data) > 65536 {
		return string(data[:65536]) + "…（已截断）", nil
	}
	return strings.TrimSpace(string(data)), nil
}

func (a *Application) ListPorts(id string) ([]ListeningPort, error) {
	data, err := a.processRun(id, portList)
	if err != nil {
		return nil, err
	}
	return parsePorts(data)
}

func processCommand(p ProcessInfo, sig string, confirmed bool) (string, error) {
	start, err := processNumber(p.Start, 1<<53-1)
	if !confirmed || (sig != "TERM" && sig != "KILL") || err != nil || start == 0 || p.PID > maxProcessID || p.PPID < 0 || p.PPID > maxProcessID || p.UID < 0 || p.UID > 4294967295 || p.Name == "" || len(p.Name) > 256 || protectedProcess(p) {
		return "", errors.New("进程受保护、参数无效或未确认")
	}
	return processSignal + fmt.Sprintf("%d %d %d %d %s %s", p.PID, start, p.UID, p.PPID, base64.StdEncoding.EncodeToString([]byte(p.Name)), sig), nil
}

func (a *Application) SignalProcess(id string, p ProcessInfo, sig string, confirmed bool) error {
	cmd, err := processCommand(p, sig, confirmed)
	if err != nil {
		return err
	}
	_, err = a.processRun(id, cmd)
	return err
}
