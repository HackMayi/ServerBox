# ServerBox

ServerBox 是面向 Linux 服务器日常运维的 Windows 桌面客户端，将 SSH 终端、SFTP 文件管理、系统监控和常用管理操作集中在一个工作区中。

项目采用 Go + Wails 构建桌面应用，前端使用 Vue 3 + TypeScript。当前版本为 `1.9.12`，仓库内的构建脚本面向 **Windows x64**。

## 界面预览

服务器总览按分组展示主机，便于区分同名的 `test` / `release`：

![ServerBox 服务器总览](docs/screenshots/Snipaste_2026-12-25_14-14-20.png)

## 主要功能

- **服务器管理**：服务器分组、收藏、SSH 配置导入，以及密码、私钥和本机 SSH Agent 认证，支持跳板连接。
- **SSH 终端**：在桌面工作区中打开和管理远程终端会话。
- **SFTP 文件管理**：浏览远程目录、上传下载文件、查看传输任务，以及编辑远程文本文件。
- **系统监控**：查看 Linux 系统指标、历史采样和告警信息。
- **进程与服务**：查看进程和监听端口，管理 systemd 服务。
- **Docker 管理**：查看和操作远程 Docker 资源及日志。
- **日志与隧道**：查看实时日志，管理 SSH 隧道。
- **运维辅助**：批量任务、常用命令、密钥管理及服务器配置备份恢复。
- **团队网关**：可选部署私有网关，导出可禁用的授权包，成员经网关登录，管理员可随时禁用并断开。
- **桌面工作区**：托盘、外观设置和独立工作区。

## 使用条件与功能边界

客户端当前构建目标为 Windows x64。远程系统管理功能主要面向 Linux，并依赖远程主机上的工具及登录用户权限：

- 系统监控依赖 Linux `/proc` 等系统信息。
- 服务管理依赖 `systemctl` 和 `journalctl`。
- 监听端口查询使用 `ss`。
- Docker 管理需要远端安装 Docker CLI，且登录用户具有相应权限。
- 结束进程功能需要远端 Python 3 和可用的 `pidfd` API。

远程编辑器支持不超过 **2 MiB** 的 UTF-8 文本，拒绝混合换行符、单独 CR 换行、符号链接及部分特殊文件。SSH 配置导入仅支持部分 OpenSSH 配置；包含不支持的 `ProxyCommand`、`Include`、`Match` 等配置的主机条目会被阻止导入。

历史监控由客户端进程执行，关闭客户端后不会继续采样；会话离线期间记录为采样缺失。独立工作区最多支持 8 个实例，配置和会话不会自动同步。

## 从源码构建

### 环境准备

建议在 Windows 环境中准备以下工具：

- **Node.js 22.13.0 或更新的兼容版本**及 npm；CI 使用 Node.js 22。
- **Go 1.26.2**，与当前 `go.mod` 声明保持一致。
- **Python 3**，确保可以通过 `python` 命令调用。
- **Windows SDK**，提供 `rc.exe`。
- **.NET Framework 工具**，提供 `cvtres.exe`。
- 构建安装包时，额外安装 **Inno Setup 6 或 7**。

项目使用 Wails v2.17.4。当前构建通过 Node.js 脚本和 `go build` 完成。

在项目根目录安装依赖：

```powershell
npm ci
go mod download
```

### 构建桌面程序

```powershell
npm run build
```

脚本依次生成图标资源、构建前端并编译桌面程序。当前版本的输出文件为：

```text
bin/github/1.9.12/ServerBox-1.9.12.exe
```

版本号从 `package.json` 读取。`npm run build:versioned` 与 `npm run build` 执行相同构建流程。

### 构建发布包

生成 ZIP 发布包及 SHA-256 校验文件：

```powershell
npm run release:pack
```

当前版本的主要产物为：

```text
bin/github/1.9.12/ServerBox-v1.9.12-windows-x64.zip
bin/github/1.9.12/ServerBox-v1.9.12-windows-x64.zip.sha256
```

ZIP 内的程序名为 `ServerBox.exe`。

生成安装程序及校验文件：

```powershell
npm run build:installer
```

当前版本的主要产物为：

```text
bin/github/1.9.12/ServerBox-v1.9.12-windows-x64-setup.exe
bin/github/1.9.12/ServerBox-v1.9.12-windows-x64-setup.exe.sha256
```

如需显式指定 Inno Setup 编译器，可设置 `ISCC_PATH`：

```powershell
$env:ISCC_PATH = "C:\Program Files (x86)\Inno Setup 6\ISCC.exe"
npm run build:installer
```

同时生成安装程序和包含安装程序的 ZIP 发布包：

```powershell
npm run release:installer
```

该 ZIP 包含 `ServerBox.exe` 和 `ServerBox-setup.exe`，以兼容现有自动更新校验。安装程序会同时写入 `serverbox-gateway-linux-amd64` 和 `serverbox-gateway-linux-arm64`。安装程序默认安装到 `%LOCALAPPDATA%\Programs\ServerBox`，使用当前用户权限。安装或更新前请退出桌面窗口。Cursor 等客户端启动的 `ServerBox.exe --mcp` 可以保持运行；若旧程序仍被占用，安装程序会先改名再写入新文件。

## 前端开发

启动 Vite 开发服务器：

```powershell
npm run dev
```

此命令只启动前端页面，并监听 `127.0.0.1`。SSH、文件传输等功能依赖 Wails 的 Go 绑定，需要桌面运行环境才能使用。

仓库当前未提供 `wails.json` 或完整桌面热更新启动脚本；需要运行完整应用时，请使用上述桌面构建流程。

只构建前端资源：

```powershell
npm run build:frontend
```

前端产物位于项目根目录的 `dist/`，由桌面程序嵌入。

## 测试与代码检查

运行前端测试、前端构建和 Go 测试：

```powershell
npm test
```

按需执行单项检查：

```powershell
npm run test:frontend
npm run check
npm run format:check
go vet ./...
node --test scripts/installer.test.mjs
```

其中，`npm run check` 包含 TypeScript 类型检查和 ESLint 检查；安装器脚本测试单独运行，不包含在 `npm test` 中。`npm test` 会重新生成 `dist/`。

## 首次连接

1. 启动桌面程序，添加服务器地址、SSH 端口和登录用户名。
2. 根据服务器配置选择密码、私钥或本机 SSH Agent 认证；需要时配置跳板连接。
3. 首次连接时，通过可信渠道核对 SSH 主机指纹后再确认。
4. 连接成功后，可进入终端、文件、监控等页面；部分管理操作需要额外权限或远端工具。

已保存的主机指纹发生变化时，应用会阻止连接。应先确认服务器重装、密钥轮换等实际原因，再更新信任信息。

## 通过 MCP 接入 Cursor

ServerBox 自带本地 stdio MCP 服务。客户端启动同一个 Windows 可执行文件并传入 `--mcp`，通过标准输入输出发现和调用工具。安装桌面程序即可使用这个入口，无需另装 MCP 插件或配置监听端口。

### 安装、授权和配置

1. 安装包含 MCP 功能的 Windows x64 安装包，或将对应发布 ZIP 中的 `ServerBox.exe` 解压到固定目录。用当前 Windows 用户打开桌面程序，在目标工作区添加服务器并核对 SSH 主机指纹。
2. 打开「设置 → MCP 授权」。默认已启用当前工作区 MCP，并开放全部已配置服务器的现有工具权限。取消勾选可排除单台服务器；如需整体停用，关闭「启用当前工作区的 MCP」并保存。授权不要求桌面端当前已连接该服务器。
3. 点击「复制 Cursor MCP 配置」。将 `serverbox` 条目合并到项目 `.cursor/mcp.json` 或用户目录 `~/.cursor/mcp.json` 的 `mcpServers` 对象中，保留已有服务。在 Cursor 的 MCP 设置中启用或重新加载 `serverbox`。
4. 在 Cursor 中要求「调用 `list_servers` 列出可用服务器」，从结果选择服务器标识。需要撤销时，在 ServerBox 中取消对应服务器，或关闭当前工作区 MCP 并保存。

以安装版主工作区为例，配置如下。将 `Alice` 和安装路径替换为本机实际值。独立工作区应使用桌面程序复制的配置，其中还包含 `--workspace=<ID>`。其他支持 stdio 的客户端使用相同的可执行文件路径和参数。

```json
{
  "mcpServers": {
    "serverbox": {
      "command": "C:\\Users\\Alice\\AppData\\Local\\Programs\\ServerBox\\ServerBox.exe",
      "args": ["--mcp"]
    }
  }
}
```

**开发与生产隔离。** 本地编译或 `npm run build` 生成的开发程序使用 `%APPDATA%\ServerBox-dev`，正式安装版和发布 ZIP 中的程序使用 `%APPDATA%\ServerBox`。服务器、凭据、指纹和 MCP 授权均随对应配置目录及工作区读取。在开发版中测试授权时，从开发版复制配置；切换到正式版时，在正式工作区单独授权并更新客户端的 `command`。如果能发现工具但服务器列表为空，先核对可执行文件路径、工作区 ID 和已保存的授权。

### 读取与写入示例

以下是 MCP 客户端的 `tools/call` 参数。将 `demo-id` 替换为 `list_servers` 返回的标识。服务日志示例读取最近 30 行；`source` 可选 `service` 或 `container`。

```json
{"name":"tail_log","arguments":{"server":"demo-id","source":"service","target":"nginx.service","lines":30,"keyword":"ERROR"}}
```

若要修改订单文件，先读取其当前文本和版本。默认权限下，`target` 使用完整路径。

```json
{"name":"read_file","arguments":{"server":"demo-id","target":"/srv/shop/data/orders.json"}}
```

核对返回的 `text`。将下例的 `version` 替换为刚读到的完整版本值，将 `text` 替换为编辑后的**整个 JSON 文件**。写操作会弹出确认框。更新成功后返回新版本。如果版本冲突，重新读取并将改动合并到最新文本。

```json
{"name":"update_file","arguments":{"server":"demo-id","target":"/srv/shop/data/orders.json","version":"<read_file 返回的 64 位小写十六进制值>","text":"{\"orders\":[{\"id\":101,\"status\":\"ready\"}]}"}}
```

### 可用工具与限制

- `list_servers`、`resolve_server` 用于发现和定位服务器。`server_snapshot` 读取状态，`list_processes`、`list_ports`、`list_services` 和 `list_containers` 支持关键词筛选。
- `tail_log` 默认取最近 50 行，范围为 1–200 行。`keyword` 在这些行的脱敏摘要中做不区分大小写的子串匹配，例如按 `ERROR` 筛选；返回条数可能少于请求行数。服务查询依赖远端 systemd 工具，容器查询依赖 Docker CLI 及相应权限。
- `list_dir` 列出 `/srv`、`/opt` 或 `/var/www` 下的目录；省略 `target` 时返回这三个根目录。`find_deployment` 在指定目录及其直接子目录中识别 Docker、Compose 或 Helm 部署标记。文件和目录工具依赖远端 `/usr/bin/python3`。
- `read_file` 仅支持上述目录中的 UTF-8 普通文件，扩展名为 `.txt`、`.md`、`.json` 或 `.csv`，大小上限 64 KiB。凭据文件、符号链接及可执行文件会被拒绝。
- `update_file` 仅更新已有的 `/srv/<应用>/data/` 下业务 JSON，文件名须符合业务文件白名单，例如 `orders.json`、`records.json` 或 `inventory.json`。新旧内容均须为有效 JSON，更新时校验版本和 64 KiB 大小限制。
- 写操作还包括 `restart_service`（具体 systemd 服务，不含受保护的系统服务）和 `run_runbook`（预置任务 `reload-nginx`）。写操作会弹出确认框。所有操作均受远端登录用户权限约束，工具不接受任意 shell 命令。未知主机指纹仍须先在桌面端连接并核实。

## 配置存储与备份

正式打包版本的主配置目录使用 `os.UserConfigDir()/ServerBox`，Windows 上通常为：

```text
%APPDATA%\ServerBox
```

本地编译、调试运行，以及 `npm run build` 生成的 `ServerBox-<版本>.exe` 使用独立目录：

```text
%APPDATA%\ServerBox-dev
```

只有安装包或发布 ZIP 中的 `ServerBox.exe` 使用正式目录。两套目录各自保存服务器、凭据、脚本、锁和 WebView 数据，互不读写。现有正式数据仍留在 `%APPDATA%\ServerBox`，不会自动复制到开发目录。

独立工作区配置位于对应目录下的 `workspaces/<ID>`。服务器信息、主机指纹、隧道及部分设置保存为 JSON；部分界面设置、常用命令及监控数据还使用 WebView 的 `localStorage`。

保存的登录密码、私钥口令和粘贴私钥使用 Windows DPAPI 保护。其他元数据并非全部加密，直接复制配置目录也不能保证跨 Windows 账户或跨机器恢复凭据。

### 普通 JSON 备份

- 主要包含服务器元数据和常用命令，不包含保存的密码、私钥口令或粘贴私钥。
- 可能包含服务器地址、用户名、密钥路径，以及命令中写入的敏感内容，应妥善保管。
- 恢复后需重新配置认证；备份中的外部私钥路径不会直接启用。
- 文件上限为 4 MiB，服务器和命令各最多 5000 项。

### 加密 SBX 备份

- 使用 Argon2id 和 AES-GCM 保护备份，可携带已保存凭据及粘贴私钥。
- 外部私钥文件只有在用户明确选择且与配置路径匹配时才会纳入备份。
- 文件上限为 32 MiB，单个密钥或秘密字段上限为 64 KiB。
- 请使用强密码并单独保管；当前未提供备份密码找回机制。

两种备份主要用于迁移服务器和常用命令，均不覆盖全部应用数据。恢复支持合并和替换，提交前创建的普通 JSON 快照也不包含完整凭据。卸载程序会保留用户配置和加密凭据。

### 团队网关与可撤销授权

个人使用仍走原来的本机直连。若要把服务器交给其他人使用，并希望之后能直接禁用，请打开左侧 **团队**：

1. 按步骤选择部署新网关、连接已有网关、导入授权包或导入网关备份。部署主机可从已保存服务器中选择，也可手动填写地址、用户和凭据；再填写成员可访问的 HTTPS 地址后自动部署。部署机可以是内网或公网；成员访问地址可以和 SSH 部署地址不同。
2. 把需要共享的服务器接入网关。网关会生成专用密钥并写入目标机，不会把管理员个人私钥交给成员。
3. 创建成员、勾选授权服务器，导出 `.sbaccess` 授权包。
4. 对方在自己的 ServerBox 中导入授权包后，即可经网关登录。
5. 管理员点击 **禁用并断开** 后，对方无法新建连接，已有会话也会被网关关闭。点击 **删除** 会移除该成员及其设备，并立即断开其全部会话。

授权包只包含网关地址、一次性邀请和证书指纹，不包含主机密码或管理员私钥。管理员或成员可在团队页用口令导出 `.sbgateway` 网关备份，到另一台电脑导入后即可继续管理或登录。若本机仍能 SSH 到部署主机，备份会带上网关数据；导入到新部署的网关时可恢复成员、授权和证书。网关不可用时，成员端不会回退为直连。部署需要目标机已安装 Docker，并会配置容器重启和开机自启；源码运行时可现场编译 Linux 网关；通过安装程序安装后，程序目录会带有 `serverbox-gateway-linux-amd64` / `arm64`。

## 项目结构

```text
ServerBox/
├── main.go                    # 桌面应用入口
├── app.go                     # Wails 绑定及生命周期
├── frontend/src/
│   ├── app/                   # 前端应用入口
│   ├── layouts/               # 工作区布局与导航
│   ├── features/              # 服务器、终端、文件、监控等功能
│   ├── bridge/                # Go 调用接口
│   ├── stores/                # Pinia 状态
│   └── shared/                # 共享组件、样式和资源
├── cmd/gateway/               # 团队网关服务
├── internal/
│   ├── application/           # 应用功能实现
│   ├── auth/                  # 认证处理
│   ├── gateway/               # 网关认证、代理与授权
│   ├── server/                # 服务器模型与仓储
│   ├── storage/               # 配置存储
│   ├── remote/                # 远程命令执行
│   └── platform/windows/      # Windows 平台能力
├── scripts/                   # 构建、安装器及测试脚本
├── .github/workflows/         # CI 与发布流程
├── dist/                      # 前端构建产物
└── bin/                       # 桌面程序与发布产物
```

## 许可证

当前仓库未提供项目许可证文件，`package.json` 也未声明许可证。使用、修改或分发前，请向项目维护者确认授权范围；第三方依赖遵循各自许可证。
