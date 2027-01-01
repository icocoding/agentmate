# Agma 本地直连协议

Proxy 在已配置的 IPv4 上提供 TLS 1.3。每个状态目录维护一份配对根证书。Proxy 使用此根证书签发绑定当前发布 IPv4 的服务证书。App 仅信任配对邀请携带的根证书，并校验发布的 IPv4。管理员入口绑定到明确的 127.0.0.1 地址及端口。

## 配对

- 管理页生成 `agma-lan://v1?origin=…&cert=…&ticket=…`。证书为无填充的 Base64URL DER。
- App 使用 32 字节随机值的无填充 Base64URL 作为 `Authorization: Bearer`，在 `POST /agma/lan/v1/pair` 提交 `ticket` 和 `label`。手机显示返回的六位核对码。
- App 在 `GET /agma/lan/v1/device` 读取状态。电脑确认后返回 `status: approved`、证书身份 `proxy_id`、配对身份 `device_id`、设备名 `label` 和 `request_version: 2`。旧版 Proxy 省略版本字段。
- 扫描同一配对根的新地址时，App 先在新地址校验证书，再使用原凭据调用 `GET /agma/lan/v1/device`。Proxy 确认原身份后，App 更新主机地址和显示资料，继续使用该设备的权限和回执。撤销后的凭据会收到 HTTP 401，此时 App 使用新凭据提交配对并等待电脑确认。
- 管理员可随时撤销配对。新设备按 Proxy 的工作区和会话配置访问，既有设备沿用已经保存的范围。v1 继续承接旧设备的项目及文字会话读取。

## 会话请求

对 `POST /agma/lan/v2/request` 发送 JSON 对象 `method` 和 `params`。新建、发送和引导还需要 `request_id`。未经授权的设备收到 HTTP 401。业务结果由 `ok`、`result` 或 `error` 返回。

| 方法 | 参数 |
| --- | --- |
| `connections.list` | 无参数。返回本机服务状态及可见连接的标识、名称、类型 |
| `projects.list` | 可选 `cursor`、`limit` |
| `threads.list` | `project_id`，可选 `cursor`、`limit` |
| `threads.open_desktop` | `project_id`、`thread_id` | macOS 本机可发送的普通 Codex 会话。Proxy 确认无执行或排队消息后解除订阅，等待原宿主卸载及写锁释放，再请求 Desktop 打开相同 ID。 |
| `threads.desktop_status` | `project_id`、`thread_id` | 查询交接状态。返回 `status`，`opening` 表示等待中，`opened` 表示系统已接受打开请求，`busy` 表示会话重新开始执行，`timeout` 表示释放超时，`failed` 表示交接失败。无记录时返回空字符串。 |
| `threads.read` | `thread_id`，可选 `project_id`、`limit`、一种翻页游标 |
| `threads.read_progress`、`threads.read_timeline` | 同会话读取，包含已结束的活动。Codex 的 progress 先返回摘要，timeline 同时返回可预览的明细 |
| `activity.list` | `project_id`、`thread_id`、同一原生轮次内的 1 到 8 个 `message_ids`。适用于 Codex |
| `activity.read` | `project_id`、`thread_id`、`message_id`、`section`（`command` 或 `output`）。分段传 `cursor`、`offset`。适用于 Codex |
| `interactions.list` | `project_id`、`thread_id`。读取当前会话待处理的审批与问答 |
| `interactions.respond` | `project_id`、`thread_id`、`interaction_id`，并提供 `decision` 或 `answers` |
| `models.list` | `project_id`，续聊传 `thread_id` |
| `reasoning.list` | `project_id`，续聊传 `thread_id`，可选 `model` |
| `permissions.list` | `project_id`，查看原会话权限时传 `thread_id` |
| `messages.send` | `project_id`、`thread_id`、`text`，可选 `model`、`reasoning_effort`、`permission_mode`、`permission_confirmed`、`attachments` |
| `threads.create` | `project_id`、`text`，可选 `model`、`reasoning_effort`、`permission_mode`、`permission_confirmed`、`attachments` |
| `messages.steer` | `project_id`、`thread_id`、`turn_id`、`text`，可选 `attachments` |
| `turns.stop` | `project_id`、`thread_id`、`turn_id` |
| `messages.queue` | `project_id`、`thread_id`。操作指定排队消息时传 `request_id`、`decision`，编辑另传 `text`，桌面引导另传 `turn_id` |
| `project.files.list` | `project_id`、`thread_id`、`project_path`，可选分页参数 |
| `project.files.read` | `project_id`、`thread_id`、`project_path`，分段读取传 `cursor`、`offset` |
| `attachments.put` | `project_id`，续聊时传 `thread_id`，以及 `upload_id`、`file_name`、`file_size`、`offset`、`chunk` |
| `files.read` | `project_id`、`thread_id`、`message_id`、`file_ref`，分段读取传 `cursor`、`offset` |
| `images.preview` | `project_id`、`thread_id`、`message_id`、从 0 开始的 `image_index` |
| `requests.status` | `params.request_id` |

本机 macOS 的普通 Codex 会话列表可包含 `writer_owner`。取值为 `desktop`、`proxy`、`other`、`none`、`unknown`，分别表示 Desktop、当前 Proxy 对应的宿主、其他进程、无人持有或持有方待查。持有方与当前宿主的 `run_status` 独立显示。缺少该字段时沿用原状态展示。

请求 ID 为 32 位小写十六进制。续聊、新建、引导和排队编辑的正文最多 24,000 个 UTF-8 字节。超限返回 `MESSAGE_TOO_LONG`，不提交给宿主。写请求只接受上述参数。新建使用被授权项目的规范目录。续聊要求原生线程归属同一项目，且具备会话发送授权。打开原会话不要求把它迁移到 Proxy。

本机 Codex Desktop 会话优先用原生项目 ID 归属。若旧会话无项目 ID，仅在工作目录与当前项目唯一的规范根目录完全一致、会话仍在当前 Codex 账号的未归档列表中时出现。已绑定其他项目、共用根目录、附属或临时会话不会因目录回退加入项目。打开旧会话时再次核对当前账号列表和项目授权。

本机 Codex Desktop 的 `project.files.list` 和 `project.files.read` 使用包含当前会话工作目录的最具体的已授权目录根。路径相对此根解析，空路径列出该根的文件。`files.read` 继续核验原消息中的引用。

模型和推理强度以电脑上 Codex 返回的目录为准，选择随原请求编号保存。提交时 Proxy 验证所选模型和档位。原会话已有执行或排队消息时，请等它们处理完再提交带设置的消息。权限入口沿用 Pro 的权限选项。Proxy 只接受命名档位，重新核验宿主支持的权限。完全访问和自定义需要发送前确认。引导携带原生轮次 ID，沿用该轮的权限、模型和推理强度。设备只可管理其提交且仍在原生队列中的消息。文件读取绑定设备、项目和原生会话，遵守项目根目录，消息文件还核验原消息中的链接。

列表中可由本机 Codex Desktop 引导的纯文字队列项带 `desktop_steer_turn`。App 提交该值为 `turn_id`、设置 `decision: "steer"`，并沿用原队列请求编号。Proxy 持久化目标轮次，桌面执行后通过原生消息确认 `steered`。`QUEUE_STEER_PENDING` 表示原请求正在核对，按原编号和轮次重试只核对回执。桌面轮次已切换时，Proxy 返回 `TURN_CHANGED` 并保留原队列。远程 Codex 连接沿用宿主提供的队列与引导。

CLI 项目可能携带 `source_id`，指向 `connections.list` 的连接。Proxy 管理的已配对设备可以看到已配置的连接，受限设备只能看到有可读项目的连接。连接目录不返回服务地址或凭据。

Codex 会话历史可通过 `image_count` 标记消息自带的原生图片。App 打开对应位置时，Proxy 重新检查项目与原生消息，再从原消息读取嵌入图片或路径。本机原生图片路径限定在获准会话工作目录的 `output/` 或 `outputs/` 下，CLI 路径走该连接配置的只读出口。返回标准 Base64 编码的 `data`，预览最多 68 KiB。Agma 已上传附件沿用 `files.read`。

内网 Codex CLI 会话的 `files.read` 使用 Proxy 私有配置的 `remote_files`。Proxy 核对手机权限、项目、原生会话、消息引用以及配置的 Codex 地址、连接 ID 和工作目录。请求只访问显式配置的只读文件出口，文件最大 8 MiB。分页游标绑定手机、项目、会话、消息、路径和文件内容。

轨迹和活动用当前设备的项目读取授权，并核验记录属于请求的原生会话及轮次。命令详情只提供已结束的记录，输出会移除终端转义。继续分段时使用响应中的 `next_offset` 和 `next_cursor`。游标绑定设备、会话、内容区域和原文。DSH Desktop 轨迹展示已结束的工具名称、状态和用时。

审批与问答只向具有原生会话操作权限的设备提供。Codex、DSH Desktop 和支持审批的内网 DSH CLI 会话可以在 `threads.read_progress` 中返回 `interaction_count`。审批只能提交该请求提供的选项，回答必须通过宿主题目校验。DSH 技术细节可完整显示时，才会向 App 提供 ACP 的一次性允许选项。完成、过期或已经提交过的请求返回 `INTERACTION_GONE`。

Codex Computer Use 的单次审批在 `interactions.list` 中返回 `kind: "computer_use"`，包含操作名 `tool`、请求说明 `reason`、参数 `detail` 和 `one_shot: true`。App 使用 `interactions.respond` 提交 `accept` 或 `decline`。Proxy 仅对 `cua_repl` 发出的 Computer Use 空表单提供此类操作。

Codex Master 的工具审批使用 `kind: "codex_master"`。Proxy 只接受 `codex_master` 的单次工具调用空表单。App 展示工具名和原始参数，按 `options` 提交 `accept` 或 `decline`。参数含敏感字段、超限或缺少必填内容时，手机只提供拒绝。其他可识别的 MCP 工具审批仅展示服务与工具名。决定绑定当前会话、原始请求和 Codex 连接，不能重复提交或授权后续调用。

`messages.queue` 返回可停止的 Codex 轮次时包含 `can_stop` 和 `active_turn`。停止请求再次核验项目、会话的控制权限与原生轮次身份。返回 `stopRequested` 表示宿主接受请求，最终状态由后续会话读取确认。

DSH 在 `threads.read_progress` 的 `execution` 中给出当前可控制的轮次标识和 `can_stop`。社区 Proxy 只会停止自己发起并仍在运行的本机 ACP 提示。宿主确认取消后，原请求回执为 `interrupted`。

`watches.list` 接受空参数。`watches.set` 接受 `project_id`、`thread_id` 和布尔值 `enabled`。两者都返回当前设备有权访问的 `watches`。每台 Proxy 可保存最多 16 个本机 Codex 会话，重新启动后仍可读取。Proxy 从 Codex App Server 查询当前状态和轮次。已配置的本机 Codex Hook 可以补充外部会话所有者收到的审批事件。具有发送权限且待审批的会话会返回 `approval_key`，用于前台提醒去重。只读设备仍可查看进度，旧版只读配对继续使用原协议。

附件以 48 KiB 或更小的 Base64 数据段发送。Proxy 返回已保存的偏移量 `next_offset`，用相同附件编号重试同一段时校验原有字节。发送、新建或引导可携带已上传完成的附件编号，最多 4 个，合计不超过 8 MiB。附件允许单独发送。发送时 Proxy 核验设备、项目及会话归属，将完成的文件保存到该项目的 `.agentmate-attachments` 目录。已发送文件沿用 `files.read` 回读。

## 回执

- `queued` 表示已入 Codex 队列。 `submitted` 表示已进入原生轮次。 `has_reply` 表示在该轮看到回复。
- `created` 带原生 `thread_id`，表示会话已创建，首条消息被明确拒绝。客户端将草稿带回该原生会话；补发需要该会话的发送授权。
- `uncertain` 表示请求可能已达到宿主，客户端应保持原请求。Proxy 可根据原生队列、轮次或消息核实状态。在结果不确定时重复同一 ID 和内容，Proxy 不再次调用宿主写入。
- `failed` 表示已知失败。原生会话已创建的情况使用 `created`。
- 同设备同 ID 和同内容查询同一回执。同 ID 不同内容返回 `REQUEST_CONFLICT`。另一设备收到 `REQUEST_NOT_FOUND`。查询时重新检查设备、项目和会话授权。

## 自动化验证

`go test -race ./...` 使用本机 TLS 和合成 Codex RPC，覆盖配对、失去响应、Proxy 回执恢复、并发重试、项目隔离、撤销和证书错误。 `cd app && flutter test` 验证持久化请求在客户端恢复后的发送条件。通过真实 Codex 测试时使用独立的配置和测试项目。

### DeepSeek Harness Desktop

`projects.list` 的 `host` 可以是 `codex` 或 `dsh`，省略或为空按 Codex 处理。DSH 项目仍使用同一个设备的项目授权。Proxy 同时核对本机 Desktop 工作区索引、会话日志中的工作目录和原生会话归属。会话返回 `id` 用于后续协议调用，以及 `native_id` 用于在手机和电脑之间核对原生标识。

`threads.list`、`threads.read` 和新建、续聊沿用现有响应格式。新建使用 Desktop 会话登记插件，缺少登记机制时返回 `HARNESS_REGISTRATION_REQUIRED`。模型、推理强度和权限由本机 ACP 配置提供。DSH 直连支持文字、图片和项目文件读取。

本机 DSH 的 `models.list` 返回 `image_models`，列出可选的图片模型 ID。空闲且有写权限的会话可通过 `attachments.put` 上传 PNG、JPEG、WebP 或 GIF，随后用 `threads.create` 或 `messages.send` 发送图片或图文消息。Proxy 在实际发送连接上再次核对 ACP 图片能力。图片由 DSH 保存，历史消息通过 `image_count` 和 `images.preview` 按原会话及消息读取。桌面队列与引导仅接受文字。

已授权的 DSH 会话读取可以返回 `harness_usage`。原生会话日志提供累计 `tokens` 和最近一次请求的 `last_request_input`，日志提供模型窗口时同时返回 `context_window`。当前 ACP 轮次报告了实时用量时，还会返回 `context` 的 `used` 和 `size`。缺少宿主记录时省略相应字段。

DSH Desktop 持有会话且本机 Proxy 已与它配对时，`threads.read_progress` 返回 `execution.can_queue`。有活动轮次时同时返回 `execution.can_steer` 和 `execution.turn_id`。`messages.send` 在该会话中加入桌面队列，`messages.steer` 必须指定仍有效的轮次。两种操作沿用桌面会话设置。配对不存在或已失效时，发送可能返回 `HARNESS_DESKTOP_PAIRING_REQUIRED`，宿主仅占用会话但没有可确认的活动轮次时会返回 `HARNESS_DESKTOP_BUSY`。DSH Desktop 返回 HTTP 401 后，Proxy 记录被拒绝的凭据。之后的进度读取停止提供桌面排队和引导能力，新凭据批准后可恢复。旧请求保留原回执。

写入发往 DSH 前，Proxy 会把项目、宿主和请求编号登记到本机回执。创建时先保存原生会话 ID，再提交首条消息。重新提交同一个请求编号只查询原回执。需要恢复时用 `requests.status`。本机 ACP 确认结束的请求返回 `has_reply`。桌面远程请求可返回 `queued` 或 `steered`。确认响应丢失时，Proxy 只按同一原生会话日志中的 RPC 编号确认提交。
