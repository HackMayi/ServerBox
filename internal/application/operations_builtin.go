package application

const builtinDiskScriptID = "00000000000000000000000000000001"

const builtinDiskScriptBody = `export LC_ALL=C
echo "======== 主机信息 ========"
hostname 2>/dev/null || uname -n
uname -sr 2>/dev/null
date 2>/dev/null
echo
echo "======== 文件系统使用率 ========"
if df -hT >/dev/null 2>&1; then
  df -hT -x tmpfs -x devtmpfs -x squashfs 2>/dev/null || df -hT
else
  df -h
fi
echo
echo "======== inode 使用率 ========"
if df -iT >/dev/null 2>&1; then
  df -iT -x tmpfs -x devtmpfs -x squashfs 2>/dev/null || df -iT
elif df -i >/dev/null 2>&1; then
  df -i
else
  echo "当前系统不支持 inode 统计"
fi
echo
echo "======== 使用率达到 80% 的挂载点 ========"
df -P 2>/dev/null | awk 'NR>1 {
  cap=$5; gsub(/%/,"",cap);
  if (cap+0 >= 80) printf "%s  已用 %s%%  可用 %s  挂载 %s\n", $1, cap, $4, $6
}'
echo
echo "======== 根目录一层占用（前 20） ========"
run_du() {
  if command -v timeout >/dev/null 2>&1; then
    timeout 45 du "$@"
  else
    du "$@"
  fi
}
if usage=$(run_du -xhd1 / 2>/dev/null) && [ -n "$usage" ]; then
  printf '%s\n' "$usage" | sort -hr | head -n 21
elif usage=$(run_du -xd1 / 2>/dev/null) && [ -n "$usage" ]; then
  printf '%s\n' "$usage" | sort -nr | head -n 21
else
  echo "当前系统不支持目录占用统计，或扫描超时"
fi
`

func builtinOperationScripts() []OperationScript {
	return []OperationScript{{
		ID:      builtinDiskScriptID,
		Name:    "磁盘空间分析",
		Body:    builtinDiskScriptBody,
		Builtin: true,
	}}
}

func isBuiltinOperationScript(id string) bool {
	for _, script := range builtinOperationScripts() {
		if script.ID == id {
			return true
		}
	}
	return false
}
