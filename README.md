# AgentMate · Agma 社区版

![Agma 社区版 Logo](brand/agma-open-source.svg)

在手机上连接 Mac 的 Codex，查看获准项目和会话，在原会话继续发送文字，或在授权项目发起新会话。Mac 保留原生会话，手机和 Mac 通过配对后的 HTTPS 直接通信。会话使用原版输入栏，可在手机上选择模型和推理强度。权限可按 Pro 的选项选择，由电脑端核验。输入栏支持把消息排队或发给正在执行的轮次，已排队消息可编辑、撤回或改为引导。会话菜单可以打开项目文件。输入栏左侧的「＋」可添加照片和文件，也可以只发送附件。每次最多 4 个附件，总大小为 8 MB。

## 安装本机 Proxy

电脑上需要 Node.js 18 或更新版本。安装后用 `agma-proxy` 启动，不必先安装 Go。

每次安装都使用最新发布包：

```sh
npm install -g --allow-scripts=agma-proxy https://github.com/icocoding/agentmate/releases/latest/download/agma-proxy-latest.tgz
agma-proxy
```

这个地址始终指向最新的 `agma-proxy-latest.tgz`。安装包包含 macOS 和 Linux 的 Proxy 程序。校验值在同一发布的 `SHA256SUMS`。打上 `v*` 标签后，GitHub 会重新打包 Proxy、构建 Android APK，并更新这些最新地址。

克隆本仓库后也可以安装 `dist/` 里的安装包。重新生成安装包：

```sh
npm run pack:dist
```

`agma-proxy` 会在 `~/.agma` 写入私有配置和状态，自动选择本机局域网 IPv4，并打开 [本机控制台](http://127.0.0.1:63660/)。若本机已安装 Codex CLI，且 `127.0.0.1:8767` 空闲，它会一并启动 Codex App Server。工作目录默认是 `~/.agma/workspace`，可用 `agma-proxy start --workspace /absolute/path/to/project` 指定。

npm 11 默认可能跳过安装脚本，所以安装命令里带上 `--allow-scripts=agma-proxy`。安装包已经带上当前平台的程序时，安装过程直接使用它。

## 安装手机 App

Android 安装包始终使用最新发布的 APK：

```text
https://github.com/icocoding/agentmate/releases/latest/download/agma-community-latest.apk
```

在手机浏览器打开这个地址并下载。允许该来源安装应用后，打开下载的 APK 完成安装。这个 APK 用于社区侧载，签名和商店分发包不同。校验值同样在发布的 `SHA256SUMS`。

iOS 目前从源码构建，见下方「构建」。

## 构建

从源码构建时，Mac Proxy 使用 Go 1.22 或更新版本。手机 App 使用 Flutter 3.47、Dart 3.13.1，以及目标平台的 Android SDK 或 Xcode。

```sh
go test ./...
go build -trimpath -o bin/agentmate-proxy ./proxy/cmd/agentmate-proxy
npm test

cd app
flutter pub get
flutter analyze
flutter test
flutter build apk --release
flutter build ios --simulator
```

发布用的 Android 安装包由 `v*` 标签的发布流程构建，产物是 `app/build/app/outputs/flutter-apk/app-release.apk`。不要把 APK 或签名材料提交进仓库。

社区 App 的 Android 和 iOS 标识均为 `app.cocoding.agentmate`。商店分发时按各平台流程配置独立签名。可通过 `AGMA_TEST_KEYSTORE` 与 `AGMA_TEST_KEYSTORE_PASSWORD` 给 Android debug 构建使用单独的本机测试签名。不要提交签名材料。

在 Darwin/arm64 上遇到旧 Go 工具链的 `LC_UUID` 或本机签名问题时，可用当前 Xcode 工具链外部链接并为本机测试签名。

```sh
CGO_ENABLED=1 go test -ldflags=-linkmode=external ./...
CGO_ENABLED=1 go build -trimpath -ldflags=-linkmode=external -o bin/agentmate-proxy ./proxy/cmd/agentmate-proxy
codesign --force --sign - bin/agentmate-proxy
```

## 连接电脑

1. 安装并启动本机 Proxy：`npm install -g --allow-scripts=agma-proxy https://github.com/icocoding/agentmate/releases/latest/download/agma-proxy-latest.tgz`，然后运行 `agma-proxy`。需要指定项目目录时使用 `agma-proxy start --workspace /absolute/path/to/project`。Android 手机从 [最新 APK](https://github.com/icocoding/agentmate/releases/latest/download/agma-community-latest.apk) 安装 Agma。
2. 已有 Codex Desktop 用户应使用能够回读原会话、且获准写入该会话的宿主。独立启动的 Codex 配置只看到其自身的会话。 [Codex App Server 文档](https://developers.openai.com/codex/app-server)
3. 需要手工指定监听地址、状态目录或配置文件时，仍可直接运行构建出的 Proxy。根据 [配置范例](protocol/proxy-config.example.json) 新建文件，填写绝对路径，对配置和 token 执行 `chmod 600`。首次启动使用权限为 0700 的专用状态目录。以下示例把 `192.168.1.20` 替换为手机可达的 Mac 私网 IPv4。

```sh
agma-proxy --listen 192.168.1.20:63661 \
  --admin-listen 127.0.0.1:63660 \
  --state-dir /absolute/path/to/agma-lan-state \
  --config /absolute/path/to/proxy-config.json
```

如果手机和 Mac 已在同一局域网，控制台能打开，但手机提交邀请后一直无法显示六位码，可在 Mac 的「系统设置 → 网络 → 防火墙 → 选项」检查实际启动的 Proxy 程序是否允许入站连接。首次运行或使用重新构建的程序时，按系统提示允许该程序的入站连接，再重试配对。 [Apple 的防火墙设置说明](https://support.apple.com/guide/mac-help/mh34041/mac)

4. 在 Mac 打开 [本机控制台](http://127.0.0.1:63660/)。右上角的「任务观察」打开 [任务观察面板](http://127.0.0.1:63660/tasks)，查看本机 Proxy 当前能读到的 Agent 会话、运行状态和最近进度。该页只观察，不发送或停止任务。「连接配置」从已连接的 Codex App Server 自动读取 Codex Desktop 项目，也会在「管理项目权限」显示 Proxy 配置中的项目。Codex Desktop 暂时无法同步时，仍可编辑已配置项目的别名、说明和新建会话权限。Codex App Server 的地址和凭据文件由 Proxy 启动配置指定。首页可生成二维码，用 Agma 的「添加连接」扫码，或粘贴页面显示的配对链接。核对手机上的六位码并确认。二维码 90 秒后失效。
5. 新配对设备使用 Proxy 配置中的项目。发送须符合宿主会话授权，新建须符合工作区配置。新会话在对应目录创建并回显原生会话 ID。App 可在会话右上角查看该 ID。
6. 手机断线后重新进入该会话，Agma 查询本机保存的请求编号。若状态为待核实，电脑可能已经处理该请求，先凭同一回执核对。新建已完成而首条消息被明确拒绝时，草稿会留在已建立的会话里。

「连接配置」也可管理 Codex CLI App Server 和 DeepSeek Harness CLI。在各自的「添加连接」中填写目标服务地址及访问令牌。手机经本机 Proxy 读取这些连接的项目。Codex CLI 使用受信任的 WSS 地址，或使用本地或私有 IP 的 WS 地址。DSH CLI 目标需运行 Agma 连接器的 `serve-dsh`，并使用 HTTPS 或回环 HTTP。

旧直连设备的证书、配对和访问范围继续有效。首次升级可复用原直连状态目录，先停止使用该状态目录的原进程。所发布的地址改变时，用同一个状态目录启动 Proxy，再用 App 扫描新地址的二维码。App 会检查原授权并更新同一张主机卡，原设备的授权范围、草稿和回执仍可使用。需要按当前配置授予新权限时，在电脑端撤销旧授权，再扫码并确认六位码。优先把 Proxy 绑定到受信任的私有网络。

局域网协议和回执状态见 [协议](protocol/LAN.md)。测试用例覆盖权限、重复提交和证书校验。真机需要验证手机到 Mac 的实际路由。Android 的测试签名 APK、iOS 模拟器产物和设备分发包有不同的签名及安装条件。

### 引导本机 Codex Desktop 的待执行消息

在 macOS 上从社区源码根构建桌面辅助程序，放在实际运行的 Proxy 旁边。运行辅助程序的本机环境需要允许辅助功能访问。

```sh
xcrun swiftc -O proxy/desktop/codex-queue-steer.swift -o agma-codex-desktop-steer
codesign --force --sign - agma-codex-desktop-steer
```

连接提供可引导轮次时，在会话右上角点「… → 引导当前执行」，核对文字后点发送。原轮次已结束时，App 保留草稿，点「更改发送方式」可解除绑定。

当 Codex Desktop 正在执行已授权会话时，手机可长按自己的纯文字队列项并选择「引导」。两版 Proxy 共用辅助程序，针对同一桌面窗口、原生队列项和活动轮次执行原生操作。App 依据原请求编号和原生轮次的回读提示结果。

### 关注 Codex 原会话

在 App 的会话菜单选择「关注会话」。首页菜单的「关注的会话」可查看当前状态、打开原会话或取消关注。

如果也要收到 Codex Desktop 或终端自己发起的审批提醒，在该 Codex 配置的 `hooks.json` 中为 `UserPromptSubmit`、`PermissionRequest`、`PostToolUse`、`Stop` 和 `Interrupt` 添加 command Hook。每个 handler 使用 `"async": true` 和 `"timeout": 3`，命令指向运行中的社区 Proxy 使用的私有状态目录。

```sh
"agma-proxy" codex-watch-hook --state-dir "/absolute/path/to/agma-lan-state"
```

在 Codex Desktop 的设置或终端 `/hooks` 中审阅并信任这些 Hook。Hook 只为已关注会话保存原生会话 ID、轮次 ID、事件和时间。原生审批在发起该会话的 Codex 中处理。有关配置格式见 [Codex Hooks 文档](https://developers.openai.com/codex/hooks)。

### 查看内网 Codex 会话中引用的文件

在运行 Codex CLI 的电脑上，用社区 Proxy 的 `serve-files` 命令共享专用的只读输出目录。命令在 127.0.0.1 上可用 HTTP。跨机器使用时，监听目标机的内网 IP，并用 Proxy 信任且与地址匹配的 TLS 证书。服务令牌至少为 32 个随机字母、数字、下划线或连字符。令牌和 TLS 私钥均置于共享目录之外。

```sh
agentmate-proxy serve-files --listen 127.0.0.1:18454 \
  --directory /absolute/project/output --token-file /absolute/private/files.token
```

在运行直连 Proxy 的私有 JSON 配置中加入 `remote_files`，然后重启该 Proxy。连接 ID 可从本机连接配置的「编辑」地址中查看。两个令牌文件位于各自电脑，保存相同的出口服务令牌。Codex 自身的访问令牌仍单独配置。

```json
{
  "remote_files": [
    {
      "connection_id": "existing-codex-connection-id",
      "codex_url": "ws://127.0.0.1:4500",
      "project": "/absolute/project",
      "directory": "/absolute/project/output",
      "origin": "http://127.0.0.1:18454",
      "token_file": "/absolute/private/files.token"
    }
  ]
}
```

`codex_url` 须与已保存的连接地址完全相同，`project` 须与宿主报告的原生会话工作目录完全相同。文件出口授权只覆盖会话消息中已引用且位于 `directory` 内的文件，例如 `[查看报告](output/report.pdf)`。文件预览最大 8 MiB。

## 许可证

仓库自有代码采用 Apache-2.0。第三方组件按各自许可使用，参见 [LICENSE](LICENSE) 和 [第三方声明](third_party/README.md)。Agma 品牌素材用于标识本项目，品牌名称和图标的使用须遵守适用的商标条款。

## DeepSeek Harness Desktop direct connection

The same LAN pairing can grant access to Codex and DeepSeek Harness Desktop projects. The Proxy discovers projects already in DSH Desktop and shows them under Connection Configuration. Use a separate project ID for a Codex workspace if the same directory is used by both hosts.

```json
{
  "dsh_desktop": {},
  "workspaces": [
    {
      "id": "dsh-example",
      "label": "Example",
      "host": "dsh",
      "path": "/absolute/path/to/example"
    }
  ]
}
```

Merge the example with your existing Proxy configuration. The Proxy looks for the signed Mac app in Applications, including through a Finder alias. If those locations are unavailable, it checks the running DSH Desktop app. Set `dsh_desktop.desktop_app` to use a specific installation and `dsh_desktop.home` to select its native DSH data directory. The Proxy checks current Desktop membership for reads, writes and receipts.

To create conversations from the phone, run `agentmate-proxy install-dsh-session-links` once for the DSH home you want to use. The command installs the existing registration plugin in that Desktop profile. Reopen DSH Desktop to load the plugin and register sessions in the project's native list. Existing conversations can be opened from authorized projects. Direct DSH supports text and project file browsing. Model, reasoning and permission controls follow the options available in the native ACP profile. App direct pairing works without an Agma account.

For photos, select a model that accepts images. The app enables the image picker for writable, idle local DSH sessions with an image-capable model. The Proxy checks ACP image support again on the sending connection. Send up to four PNG, JPEG, WebP or GIF images totaling at most 8 MiB, with or without text. Desktop queueing and steering accept text only.

To queue a message or steer an active turn while DSH Desktop holds the conversation, sign in to the same DSH host as its owner in a browser. In DSH Desktop 0.3.0-rc.2, the native window hides the Remote Connections panel. Start DSH Desktop from a terminal, open the local browser sign-in link it prints, and choose **Settings → Remote Connections**. Keep the sign-in link private. Pass the host's loopback address and the running Agma Proxy's state directory to the pairing command.

```bash
agentmate-proxy pair-dsh-desktop --url http://127.0.0.1:<port> \
  --state-dir /absolute/path/to/agma-lan-state
```

Replace `<port>` with the DSH host's listener port. Under **Pair requests**, approve the code that matches the code printed by Agma Proxy. Queueing and steering use the original native conversation and its existing model, reasoning and permission settings. Steering also requires an active turn. The App continues to use its existing connection to Agma Proxy.

On DSH Desktop versions with Device Hub, the paired device appears as **Agma Proxy** under **Remote Connections → Device management**. Sign out that entry from the owner browser to revoke the Proxy's Desktop credential. To register an existing pairing or restore its device entry when Desktop restarts on the same loopback address, use the same Proxy state directory:

```bash
agentmate-proxy pair-dsh-desktop --register-device \
  --state-dir /absolute/path/to/agma-lan-state
```
