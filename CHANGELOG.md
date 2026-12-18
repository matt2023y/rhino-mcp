# 变更记录

## 2026-12-18 — KeyShot GPU 渲染交付规范

- Rhino Skill 增加 KeyShot GPU 渲染交付流程，要求保留 CAD 源件、独立生成和验证高精度网格、保留组件和材质、核对导入姿态。

## 2026-12-18 — 3.5.0 分步构建与组件库

- 保存需求和总体草稿，按基准、主形、特征、单件检查、组装、整机检查推进。project_status 增加 workflow。已登记特征的普通 Python 替换走修订核验，联动尺寸比较允许浮点舍入误差。
- build_sequence 按特征执行，每步独立记录和刷新。build_control 和 rhino-tool control 支持状态、暂停、单步、继续、停止、调速。默认间隔仍为 0.3 秒。新增 make control 和 make test-workflow。
- 1132 插件通过 workflow 标识新增能力，支持 verify_part、受保护特征、进度提示、结构化回滚与几何导出。撤销已确认的失败保留在日志中，后续重放跳过。失败或未知状态仍需检查并修正。
- component_library 保存独立 3dm、按特征拆分的 Python 和参数、版本清单。用摘要绑定恢复预览与目标计划、日志。快照的 Block 在世界坐标展开，恢复按已审阅的 Python 特征逐项执行。
- make check、make test-race、1056 的 make test-live 均通过。1132 的 PartRevision 与 AssemblyCheck 代码另行编译，在 Rhino 独立文档测试了实体和 Block 的导出与重新读取。完整 1132 插件仍需在 Windows 加载后复测。

## 2026-12-18 — 3.4.1 建模步骤间隔

- 实时建模、参数化重建和独立重放统一默认间隔 300 毫秒。等待在 Go 客户端执行，保留重放的 --step 自定义选项。Skill 要求每个可见步骤独立执行并刷新视图。沿用 Rhino 插件 1056。

## 2026-12-18 — 建模流程调整

- Skill 先展示需求对应的整机方案，再拆解组件、定义接口、逐件独立构建和检查，最后组装并按整机目标验收。沿用已有工具与日志阶段。

## 2026-12-18 — 3.4.0 组件依赖和联动尺寸

- 建模前拒绝循环替换、文件混用及环境不匹配。BOM 基准自动加入依赖，旧日志按历史顺序补算。保留显式前置步骤。
- BOM 支持 links 线性尺寸关系。rebuild 预览展示下游 linkedDimensions，逐件重建自动更新派生尺寸。项目状态单列清单验收与只读失败，查询失败不再阻塞重建或重放。
- 插件在 UI 线程再次检查文件标识，参数化脚本失败时仅对可确认的独立撤销记录尝试回滚。doctor 增加 componentRollback。局域网继续沿用 HTTP 和原认证。
- 测试覆盖跨文件、循环、只读失败、隐式依赖、公式投影与数量变更。局域网复测 1056 插件，八项几何、文件重开和修订漂移检查通过。
- 1056 实测中，无几何写入的参数化请求因返回无效 JSON 触发插件撤销确认。make test-live 新增独立无界面文档撤销测试，按对象 ID 确认原对象保留、新对象移除。两项测试分开执行，未在活动文档中创建几何后触发失败。

## 2026-12-18 — 3.3.1 实体包覆修复与实机回归

- 在 Windows Rhino 9.2、插件 2026.12.18.1035 复现完全包覆返回零体积。新版先识别重合实体，对空布尔结果再检查边界和严格包含，无法判定时停止。doctor 新增 containmentCheck。
- 在同一 Rhino 进程中使用隔离编译的修复代码复测。8 × 8 × 2 mm 的 Block 完全包覆为 128 mm³，局部穿透为 64 mm³，重合为 400 mm³，接触为零。临时 .3dm 重新打开后零件与 Block 的修订检查通过，移动零件后检测到变更。
- 新增 make test-live，独立验证实际安装的插件。旧版 1035 预期无法通过。默认 make check 不接触远端。
- project_status 递归标记间接失效步骤，拒绝越过失效前置步骤重建。更新三层依赖回归和 Skill 的 .NET 数值转换提示。

## 2026-12-18 — 3.3.0 重放顺序、跨会话续建与诊断

- 重放按依赖和原建模顺序安排，重建解析替代链，支持仅刷新依赖。禁止跨工具、跨零件、跨 kind 替代。配合检查限制实例对、轴和模式。
- 新版插件为已保存文档的参数化零件保存修订标记及几何指纹。再次打开原文件后，校验主机和路径摘要、单位、容差、步骤和几何。旧日志保持原会话限制。
- 新增 project_status、make doctor、rhino-tool doctor，支持离线项目状态、现场修订检查、连接和插件能力诊断。局域网增加 172.16.0.0/12，继续采用 HTTP 与 Bearer。
- 增加替代、依赖链、跨会话模拟、诊断和网段边界回归测试。真实 Rhino 的跨重启保存及 Block 指纹需配套插件实机验证。

## 2026-12-18 — 默认开启插件局域网监听

- 首次启动和未设置 allowLan 的有效旧配置默认启用局域网。显式 false 继续仅监听本机。配置损坏或读取失败时保留本机访问，避免绕过原有关闭设置。
- 保留来源地址限制和 HTTP Bearer 认证。新增启动、旧配置、显式开关与读取失败测试，更新安装说明和 Skill。

## 2026-12-18 — 3.2.0 配合检查和参数化重建

- 新增 check_fit，按模型和两个实例编号做只读实体布尔相交，支持世界轴包围盒定向间距、中心偏移与公差判断。计算失败和尺寸不合格都会阻止重放。
- 新增 script.parameters 和 rebuild。提供原脚本、参数差异、组件树和步骤依赖影响预览。执行前复核摘要和绑定文档，重建后写入替代记录，装配检查自动关联当前参数化步骤。
- 保持局域网 HTTP 与 Bearer 认证。增加 make check-packages 核对双平台交付包。补充尺寸判定、参数变更、重建预览与重放测试。实际 Rhino 的 Block 变换、布尔计算和 Python 执行仍需在宿主验证。

## 2026-12-18 — 组件规划、装配核对与文档绑定

- Skill 增加产品拆解、骨架布局、分件试装、装配验证和变更流程。plan 保存有序 BOM；模型与实例使用对象属性区分。verify_assembly 将预期数量快照写入日志，核对成品标记、数量和几何有效性。配合、干涉和运动仍需针对具体设计检查。
- 新增 inspect 分页查询、Python mcp_result JSON 输出、任务状态和排队取消。脚本和宏尝试建立独立撤销记录，未自动执行全局 Undo。截图改用 Go 等比缩放与透明留边，移除插件对 System.Drawing.Common 的直接依赖。
- 插件与 Go 同步切换至 /mcp/v2，默认只监听本机。allowLan 显式启用局域网，HTTP 未加密。多实例使用 RHINO_INSTANCE_PID 选择，可用 RHINO_CONNECTION 指定 local、remote 或 auto。
- 每个会话和每次独立重放绑定目标实例及文档，重放校验已有单位、容差与显式依赖。历史无环境字段的日志仍可读。修复空白标签污染日志，缓存最近模型的已校验步骤元数据，分离建模队列与控制请求。
- make package-windows 和 make package-macos 均先构建当前插件。增加 make test-race、Go 模拟端点和插件逻辑测试。真实 Rhino 加载、撤销、视口截图与几何执行需要目标宿主验证。

## 2026-10-08 — 增加 Windows UPX 与 macOS 原生二进制压缩

- `make build-windows` 和 `scripts/build.ps1` 在 Go 构建后使用 UPX 压缩 server 和 tool；Make 入口通过 `UPX` / `UPX_FLAGS` 配置，PowerShell 入口通过 `-UpxPath` / `-UpxArgs` 配置。
- macOS ARM64 二进制完成签名后，使用系统 `ditto --hfsCompression` 在支持的 APFS/HFS+ 卷上透明压缩；`make compress-macos MACOS_BIN_DIR=...` 可对已安装目录执行同样处理。macOS package 文件夹中的二进制也会透明压缩；README 说明从 ZIP 提取时启用文件系统压缩的命令。
- 根据目标平台只需 Apple Silicon 的要求，`build-macos` 改为仅构建 ARM64，去掉 Universal/lipo；macOS ZIP 文件名和安装说明同步标记为 arm64。
- UPX `--force-macos` 虽可打包 Mach-O，但本机压缩产物被系统终止；不将该模式用于 macOS 构建。

## 2026-09-27 — 修复截图空图误报和大图响应截断

- `plugin/RhinoMcpPlugin.csproj` 在构建时自动生成 `yyyy.M.d.Hmm` 形式的 Yak 版本号（年、月、日、时分均用点分隔；月、日不补前导零，避免 Yak 版本解析歧义）；`plugin/manifest.yml` 保持 `version: $version`，Yak 会从程序集版本生成包版本和文件名。
- 根据目标 Rhino 中原生 `ScreenCaptureToFile` 可用而 `ViewCapture.CaptureToBitmap` 返回空图的验证结果，截图改为执行原生 `ScreenCaptureToFile` 写入临时 PNG，再缩放到请求尺寸并返回；沿用当前视口透明背景和网格设置。
- 临时 PNG 固定为 `rhino-mcp-screencapture_<进程ID>.png`；每次调用写入前删除旧文件，读取、缩放和编码完成后立即删除，避免截图调用不断生成新的临时文件。
- 插件校验截图尺寸并拒绝全透明像素缓冲区；临时文件和位图资源在返回前及时释放，不修改几何或相机。
- Go 端在输出截图前完整解码 PNG，限制尺寸与总像素并检查透明通道；普通调用、独立重放和兼容 replay 模式均拒绝损坏或全透明图片。允许合法的不透明纯色画面。
- 截图响应读取上限由 24 MiB 提升为 128 MiB，其他操作保持 24 MiB；通过多读取一个字节识别超限，明确报错且不自动重发。
- 新增 PNG 内容、错误记录、重放停止及大响应边界回归测试；将原有校验和无效的固定 PNG 测试样本替换为实际编码生成的图片。
- 新增 `make check` 统一运行 Go 测试、vet、插件配置测试与 Release 编译，README 补充截图行为和验证范围。
- 验证：`make check` 全部通过（Go 回归测试、vet、插件配置测试、Release 编译），插件编译 0 警告 / 0 错误，`git diff --check` 通过；`make package-plugin` 会生成当前时间版本的 `dist/yak/rhinomcpplugin-<yyyy.M.d.Hmm>-rh8_19-any.yak`。未安装已生成的 Yak，尚未在目标 Rhino 内进行实际截图验证。

## 2026-09-22 — 精简安装说明

- 将两份详细安装文档替换为根目录 `INSTALL.md`，中英文仅保留选 ZIP、交给 Codex 安装 skill、输入“配置 犀牛 MCP”并按提示完成的流程。
- 按要求将安装说明文件名统一为大写 `INSTALL.md`，同步更新 README 链接。
- README 更新为新文档入口，未改动或执行打包。

## 2026-09-22 — ZIP 中英文安装说明

- 新增独立文档 `README.zh-CN.md` 和 `README.en.md`，说明 Windows x64 / macOS Universal 选包、skill 安装、STDIO MCP 注册、Rhino 插件安装和同机/跨机器配置。
- 明确 ZIP 按 AI/MCP 电脑系统选择、远程 `.env` 的位置、本地配置优先级，以及当前插件接受的客户端 IPv4 范围。
- 根 README 增加文档入口；修正 `.env.example` 中插件会读取该文件的过时注释。TOML 示例和本地文档链接已验证。
- 按用户补充要求撤回说明文件的打包集成，保留独立文档，不再执行打包；此前生成的本地 ZIP 未删除或再次修改。

## 2026-09-22 — 补充 Git 忽略规则

- 补充本地环境配置、Rhino 连接配置、临时建模产物、Go 测试及覆盖率输出、Python 缓存和系统/编辑器临时文件的忽略规则。
- 保留现有构建目录、模型记录和 Yak 工具忽略规则，继续允许提交 `.env.example` 与模型日志目录的 `.gitkeep`。

## 2026-09-22 — 打包逻辑迁入 Makefile

- 将 `scripts/package/main.go` 的文件清单、临时目录组装和 ZIP 生成改为 Makefile 内的 shell 命令，移除 Go 打包程序。
- 新增 `package-assemble-windows` / `package-assemble-macos`，保留输出路径、唯一 Yak 校验、macOS 执行权限及组装失败时保留旧包的行为。
- Windows PowerShell 入口改为调用 Makefile，提前检查所需 shell 工具；README 同步说明 Windows 的 MSYS2 工具依赖。
- 打包回归测试改为调用实际 Makefile 目标，覆盖文件白名单、两端归档内容、执行权限和失败保护。
- 验证：`go test ./...` 通过，包含带空格路径及 ZIP 生成失败场景；Windows PowerShell 入口尚未在 Windows 实机验证。

## 2026-09-21 — Skill 安装与初始化引导

- Rhino MCP skill 新增安装、设置和初始化的逐问流程：第一问先确认 Rhino 与当前软件是同一台还是不同电脑，再从 skill `bin/` 使用 Yak 安装 `.yak` 并确认完全重启 Rhino。
- 同机连接由工具自行读取活动端点或 `config.json`；远程连接先提示 Windows 配置路径并逐项索取配置 JSON、机器地址，再写入 skill 根目录 `.env` 和验证健康状态。
- 明确 `config.json` 仅包含 port/token，`addresses` 不是输入配置；本地端点会覆盖远程 `.env`，发生冲突时须先说明并单独询问是否停用本地配置。
- 远程 Windows 安装分支改为逐个询问 Rhino 8 安装目录和 `.yak` 放置目录，再结合 skill 中的实际包名生成无占位符、带完整引号的 PowerShell 安装命令。

## 2026-09-21 — 插件仅通过 Yak 交付

- 移除 Windows/macOS skill 文件夹及 ZIP 中单独的 `.rhp`、macOS `.rhp` 目录和 `.deps.json`，插件仅以 `bin/*.yak` 交付；Yak 内部保留必要的程序集和依赖清单。
- 更新 README、插件说明和 skill 安装步骤，统一使用本地 Yak 安装命令后重启 Rhino。
- 已重新生成两个平台发布包；打包器测试通过，确认文件夹和 ZIP 无单独 `.rhp` / `.deps.json`，且内嵌 Yak 完整、其中程序集与原始构建产物一致。

## 2026-09-21 — Skill 压缩包包含 Yak 安装包

- Windows/macOS skill 文件夹和 ZIP 的 `bin/` 新增本次生成的 `.yak` 插件安装包，保留原有插件文件及依赖清单。
- Makefile 的两个平台打包入口自动执行 `package-plugin`；Windows PowerShell 打包脚本使用 Rhino 8 自带的 Yak（支持 `-Yak` 覆盖）。
- 当前 Yak 构建保存于 `.build/yak-package/`，打包器要求其中恰好一个 `.yak`，避免漏包或混入历史版本；补充归档内容和失败时保留旧包的验证。
- 已重新生成两个平台 ZIP；打包器测试、ZIP 和内嵌 Yak 完整性、内嵌插件一致性及 macOS 执行权限检查通过。Windows PowerShell 脚本未在本机执行验证。

## 2026-09-21 — Yak 插件包

- 新增 `plugin/manifest.yml` 和 `make package-plugin`，使用项目根目录的 Yak 打包现有 Release 插件，版本从程序集读取，默认平台为 `any`，输出到 `dist/yak/`。
- 使用临时目录限制包内容为 `.rhp`、`.deps.json` 和 manifest；支持覆盖 Yak 路径、平台和运行时目录，保留现有 skill 打包流程。
- 根目录的 macOS ARM64 Yak 已替换为 .NET 8 版本；打包使用 `DOTNET_ROOT` 或自动定位的 .NET 8，不再依赖临时安装的 .NET 10，插件继续使用原 .NET SDK 构建。
- 已用 Yak 0.15.1 / .NET 8 生成 `rhinomcpplugin-1.0.0-rh8_19-any.yak`；压缩包完整性、文件清单和包内插件与输入产物的一致性检查通过，尚未在 Rhino 内安装加载验证。

## 2026-09-21 — 插件配置只使用 config.json

- Rhino 插件移除 `.env` 读取路径；缺少、无法读取或格式无效的 `config.json` 会记录警告并回退到旧端点或动态端口和随机 token，不再阻止插件启动。
- 删除插件配置解析器中的 `.env` 逻辑，并同步 Windows/macOS Skill 与插件说明。

## 2026-09-21 — Rhino 插件启动加载

- 为 `RhinoMcpPlugin` 声明 `PlugInLoadTime.AtStartup`，确保 Rhino 8 重启时自动执行 `OnLoad` 并启动 MCP 监听器；重新编译 Release 插件。

## 2026-09-21 — Windows / macOS 独立发布包

- `dist/windows` 和 `dist/macos` 各自包含完整 skill 目录及 ZIP；新增 `package-windows`、`package-macos`，`package` 一次生成两个包。
- 编译中间产物统一到 `.build`。Windows 为 amd64 exe；macOS 合并 Intel/Apple Silicon 为 Universal 程序，并进行本地 ad-hoc 签名。macOS 构建需要系统 `lipo` 和 `codesign`。
- Rhino 插件改为 AnyCPU；Windows 在 `bin` 放 .rhp 文件，macOS 在 `bin` 放 .rhp 插件包目录及程序集。ZIP 保留 Unix 执行权限。
- Skill 增补 macOS 程序路径、配置目录、插件安装和 replay 用法；两端日志仍与 SKILL.md 同级。测试覆盖平台清单、权限和新编译目录定位。
- 已实际生成两套 ZIP；Go tests/vet、插件配置及 skill 校验通过。macOS 解压后的配置定位、MCP 初始化/工具列表、Universal 架构及签名校验通过；尚未在两端 Rhino 内加载插件验证。旧单平台生成产物已移出 dist，保留在临时备份目录。

## 2026-09-21 — 插件与日志目录调整

- 发布包的 Rhino 插件及 deps.json 移到 `bin`，与两个 Go exe 同目录。
- 日志目录统一命名为 `models-logs`，始终紧邻 `SKILL.md`：源码项目为 `skills/rhino-mcp-modeling/models-logs`，发布包为根目录下的 `models-logs`。
- 同步 config 输出、自动记录、replay、打包清单、忽略规则及 skill 文档。旧项目日志目录只有占位文件，已迁移该占位文件。
- 验证通过：Go tests/vet、插件配置路径测试、源码和发布 skill 校验、Windows/插件构建及 ZIP 完整性检查；已按新目录重新生成发布包。

## 2026-09-21 — 自包含 skill 发布包

- 新增 `make package` 和 Windows `scripts/package.ps1`：先构建 Windows amd64 server/tool 与 Rhino 插件，再按明确清单复制到 `dist/rhino-mcp-modeling` 并生成 ZIP。
- Skill 内包含 `bin` 二进制、插件、inspect 脚本、配置模板及空日志目录；SKILL.md 明确二进制相对路径、绝对路径调用方式和插件位置。实际配置、历史日志和源码不进入发布包。
- Go 工具及插件支持从安装后的 skill 目录定位 `.env`，运行记录仍写入根目录下 `skills/model-logs`，可从任意工作目录启动。
- 增加发布清单/ZIP 内容及缺失产物保留旧包测试，扩展独立 skill 路径探测测试。
- 验证通过：Go tests/vet、插件配置测试、Release 构建、源 skill/发布 skill 格式校验以及 ZIP 完整性检查。实际生成约 5.5 MiB 的 Windows x64 发布包；尚未在 Windows Rhino 中实机加载。

## 2026-09-21 — 按最终要求拆分

- 用 `rhino-mcp-server.exe` 提供三个 MCP 工具及自动记录；`rhino-tool.exe` 仅负责 config/replay，重放直接调用 Rhino HTTP 接口，移除额外 MCP client 实现。
- 将原 Rhino 插件源码整理到 `plugin/`。启动优先复用用户目录持久配置，缺席时迁移旧端点或读取 .env，仍无配置则生成。首次结果原子保存；冲突实例使用临时端口，不覆盖已有配置。
- Go 端依次读取活动端点、持久 config.json、交付根目录 .env；所有记录和重放产物继续统一到 `skills/model-logs`。
- Skill 收敛为建模规范、MCP server 配置和 Replay 三部分；工具参数公开 `journal`，可直接指定模型、步骤和替代关系。
- 基础 Makefile 和 PowerShell 脚本构建两个 Go 程序，增加插件构建及配置测试入口。测试覆盖独立重放、配置优先级、自动记录和插件配置持久化；未操作现场模型。
- 实际验证：Go 全部测试与 vet 通过；两个 Windows amd64 exe 构建成功；插件 Release 构建通过（0 错误、0 警告）；配置持久化/并发/解析测试通过；原 23 步日志离线校验及 skill 格式校验通过。尚未进行 Windows Rhino 真机加载测试。
