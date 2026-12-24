---
name: serverbox-release
description: 构建和发布 ServerBox Windows GitHub／内网固定更新渠道。用户要求打包、生成安装包、发布版本、更新 GitHub Release 或内网更新文件时使用。支持发布前校验、失败重试和结果验证。
---

# ServerBox 打包发布

在包含 package.json 和 scripts/build.mjs 的项目根目录执行。使用中文沟通；用户要求提交时，提交信息使用中文。优先复用项目脚本，不手工拼包或改更新渠道。

## 固定约定

- 渠道为 github / internal，编译进 EXE，不允许运行时切换或自动回退。
- 两渠道共用 package.json 版本号，输出到 bin/<channel>/<version>/。
- 安装器 AppId、安装路径、配置目录保持一致，两渠道安装时互相替换。
- GitHub 目标为 HackMayi/ServerBox；内网通过 HTTPS latest.json 提供更新，版本文件位于同目录 releases/<version>/。
- 复用 scripts/build.mjs、installer.mjs、release.mjs、publish.mjs 及对应测试；先阅读这些文件，核对当前参数和行为。

## 发布前准备

1. 检查 git status、远端、版本及远端标签。保留用户已有修改。检查目标 Release 是否已存在；不要覆盖已发布版本或移动标签。
2. 若需要新版本，先从上下文确定版本；无法确定时询问。同步 package.json、package-lock.json 根版本和 packages[""] 版本，以及 internal/application/product.go 默认 ProductVersion。正式构建会用链接参数注入版本。
3. 确认发布渠道。内网需要 SERVERBOX_INTERNAL_UPDATE_URL（真实 HTTPS latest.json，可自定义端口）和 SERVERBOX_INTERNAL_PUBLISH_DIR（与网址对应的本地绝对目录或 UNC 共享目录）。Git 远端地址不等于更新站点地址；不要猜测或使用示例地址打正式包。
4. 确认 Node、npm、Go、Python、Inno Setup ISCC 和 GitHub CLI。先检查 PATH、ISCC_PATH、标准安装位置，再检查已知工具缓存。本机历史使用过 $env:TEMP\ServerBox-Inno\ISCC.exe 和 $env:TEMP\ServerBox-gh-144\bin\gh.exe；仅在存在时使用，不依赖缓存必然存在。
5. 通过 gh auth status 检查认证。缺认证时引导用户在自己的终端执行 gh auth login --hostname github.com --git-protocol https --web；不要要求用户在聊天中粘贴 token，也不要输出本机凭据。gh 登录不等于 Git 推送凭据已就绪。
6. 用户请求发布授权上传对应渠道产物；创建提交和推送代码仍需遵守本次会话授权。不要擅自提交整个脏工作区或给旧提交打新版本标签。GitHub 发布脚本使用 --verify-tag，因此公开发布前远端 v<version> 标签必须对应本次源码。

## 检查

执行 npm run check、npm run test:scripts、npm test、go vet ./...。PowerShell 5 不支持 &&；分别执行并检查退出码，不能让后续成功掩盖前面失败。检查前确认没有重复运行的构建。两渠道构建必须串行，因为共用 dist 和图标资源。

## GitHub 渠道

设置真实可用的 ISCC_PATH，必要时仅在当前进程 PATH 加入 gh 所在目录。

```powershell
npm run release:github
npm run publish:github -- --dry-run
```

核实 bin/github/<version>/ 下 EXE、ZIP、安装器、两个 SHA256 文件及 release-manifest.json。dry-run 只验证本地产物，不联网、不代表具备发布权限或远端标签存在。

确认检查通过、认证就绪、远端标签对应本次代码后执行：

```powershell
npm run publish:github
```

通过 gh release view v<version> --repo HackMayi/ServerBox 核实 Release 已公开、版本和资产齐全。必要时下载至临时目录核对 SHA256。输出可点击 Release 链接。不要仅根据上传命令启动就宣布成功。

## 内网渠道

只使用用户提供或已有可信配置中的真实值；以下尖括号为占位符，执行前替换：

```powershell
$env:SERVERBOX_INTERNAL_UPDATE_URL = "<HTTPS latest.json URL>"
$env:SERVERBOX_INTERNAL_PUBLISH_DIR = "<绝对目录或 UNC 共享目录>"
npm run release:internal
npm run publish:internal -- --dry-run
npm run publish:internal
```

脚本先上传并校验版本文件，再原子替换 latest.json；发布锁防止并发，禁止 latest 降级，拒绝覆盖同版本不同内容。不绕过这些保护。当前发布器支持目录和 UNC，不支持直接 SFTP 或 Gitea Release；若目标不同，明确指出并按用户目标扩展，不能宣称已支持。

发布后从实际 HTTPS 地址读取 latest.json，确认 channel 为 internal、tag_name 为 v<version>，资产网址和大小正确；通过实际 HTTP 下载验证 ZIP 与校验文件一致。仅目录复制成功只能证明文件已落盘，不能证明站点可访问。使用系统证书信任，不能关闭 TLS 校验。

## 失败处理

- ISCC 缺失：查找已有编译器；如需安装，使用官方来源。不能把仅生成 EXE 说成完整发布成功。
- GitHub 上传中断：保留相同构建产物，重跑 publish:github；脚本验证草稿已有资产后只补缺失文件。拒绝冲突时排查版本和产物，不使用覆盖参数绕过。
- 内网发布失败：检查共享目录权限、锁持有者和站点路径映射。未确认锁已失效前不删除锁。不要手工提前更新 latest.json。
- 缺内网地址或用户选择暂缓：继续 GitHub 和 Skill 等独立工作，明确内网未构建／未发布。
- 当前渠道失败不阻止其他已授权且条件齐备的渠道；分别报告结果。

## 交付

报告版本、各渠道包的路径、检查结果、实际发布链接或内网地址、尚未完成事项及原因。区分“已编译”“已生成安装包”“已上传”“已验证线上更新”。不要泄露认证信息。用户未要求时不自动创建提交或推送。
