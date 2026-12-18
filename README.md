需要自己下载 [.NET 8 版本的 yak cli程序](https://developer.rhino3d.com/guides/yak/yak-cli-reference/) 并授权, 直到可以运行 yak 不报错;

# Rhino MCP — Windows / macOS

本目录可单独复制使用，包含两个 Go 程序、Rhino 插件源码和精简建模 skill。

安装与配置见 [INSTALL.md（中文 / English）](INSTALL.md)。

```text
src/
├── .build/                    windows / macos 中间编译产物（不提交）
├── dist/                      windows / macos 各自的 skill 文件夹和 ZIP
├── cmd/
│   ├── rhino-mcp-server/
│   └── rhino-tool/
├── internal/rhino/             共享配置、插件通信、日志实现及测试
├── plugin/                    C# Rhino 8 插件源码与配置测试
├── scripts/build.ps1          Windows Go 构建脚本
├── Makefile
├── .env.example
└── skills/
    └── rhino-mcp-modeling/
        ├── SKILL.md           建模规范、MCP server 配置、Replay
        ├── scripts/inspect.py
        └── models-logs/       记录、截图、重放结果，与 SKILL.md 同级
```

正常建模：AI 应用 → Go MCP server → Rhino 插件。重放：Go tool → Rhino 插件。程序运行无需 Node.js 或另外的 MCP client。

## 配置与插件启动

本地配置目录在 Windows 为 `%USERPROFILE%\.rhino-mcp`，在 macOS 为 `~/.rhino-mcp`：

| 文件                          | 用途                                                  |
| ----------------------------- | ----------------------------------------------------- |
| `config.json`                 | 持久化 `port`、`token`，跨 Rhino 重启保留             |
| `plugin-port-<pid>-<id>.json` | 当前实例实际端口、token、进程号及地址，正常关闭时删除 |

插件启动首先读取持久配置；不存在或无法读取时尝试迁移已退出实例的端点配置；仍没有时使用系统分配端口并生成随机 token。监听成功后原子保存首份 `config.json`，每个实例单独发布端点文件。已有配置不被后启动实例覆盖；端口被占用时，新实例改用动态端口和新 token。插件不读取 `.env`，缺少或损坏的 `config.json` 不阻止启动，会走动态配置兜底。

**升级时同步更新插件、server 和 tool**。插件命令端点为 `POST /mcp/v2`，旧版不能混用。健康检查仍是带 Bearer 的 `GET /health`。默认监听所有 IPv4 接口，仅接受本机 127.0.0.1、10.x.x.x、172.16.x.x 至 172.31.x.x 和 192.168.x.x 来源。首次启动和旧配置缺少 allowLan 时均开启局域网。已有 `"allowLan":false` 继续仅监听本机，删除该字段或改为 true 后重启即可开启。配置损坏或读取失败时仅监听本机。HTTP 不加密，跨网络优先使用安全隧道。不要将 token 发到聊天或提交到仓库。

Go 进程环境变量 `RHINO_CONNECTION` 默认 auto，依次使用实例文件、持久化 config.json、交付根目录 .env。local 仅使用本机配置，remote 仅读取 .env 的 RHINO_HOST、RHINO_PORT、RHINO_TOKEN（至少 32 字符）及可选 RHINO_REQUEST_TIMEOUT_MS（默认 120000，上限 600000）。本地端点始终指向回环。用 `make config` 查看候选，多个实例必须设置 `RHINO_INSTANCE_PID` 选中唯一 PID。每次 MCP 会话及独立重放只绑定一次，插件在 UI 线程校验实例、文档运行序号、单位、容差。切换目标后需重新启动 MCP 会话。

开发产物位于 `.build/windows` 和 `.build/macos`；发布程序和插件位于 skill 的 `bin` 下。程序从自身路径定位根目录，路径不标准时设置 `RHINO_ROOT`。真实配置和旧模型记录不会复制进发布包。

## 打包 skill

在仓库根目录运行以下命令；已经位于本目录时省略 `-C src`：

```sh
make -C src package-windows   # Windows x64
make -C src package-macos     # macOS ARM64：Apple Silicon
make -C src package           # 两个平台
make -C src check-packages    # 用 unzip 和 cmp 核对两个 ZIP、程序、Skill 和 Yak
```

需要 Go 1.22+、兼容 net7.0 的 .NET SDK、Yak，以及 `make`、POSIX shell、`zip` 和常用文件命令（`mktemp/cp/chmod/mv/rm`）；当前根目录 Yak 使用 .NET 8。macOS ARM64 构建另外需要 macOS 的 `codesign`；产物仅支持 Apple Silicon。Windows 可安装 MSYS2 工具并加入 PATH，再运行 `powershell -File .\scripts\package.ps1`，脚本构建后调用 Makefile 的 shell 打包命令；默认调用 Rhino 8 自带的 Yak，可用 `-Yak` 指定其他路径。

Makefile 打包会编译对应平台的两个 Go 程序，并重新编译 Release 插件、生成 Yak 包。然后按文件清单复制并生成各平台的 ZIP。两个 ZIP 的插件均以 `bin/*.yak` 安装包交付，`.rhp` 和依赖清单仅保留在 `.yak` 内部。输出：

```text
dist/
├── windows/
│   ├── rhino-mcp-modeling-windows-amd64.zip
│   └── rhino-mcp-modeling/
│       ├── SKILL.md
│       ├── bin/               两个 .exe、*.yak
│       ├── scripts/inspect.py
│       ├── .env.example
│       └── models-logs/.gitkeep
└── macos/
    ├── rhino-mcp-modeling-macos-arm64.zip
    └── rhino-mcp-modeling/
        ├── SKILL.md
        ├── bin/
        │   ├── rhino-mcp-server
        │   ├── rhino-tool
        │   └── rhinomcpplugin-<版本>-rh8_19-any.yak
        ├── scripts/inspect.py
        ├── .env.example
        └── models-logs/.gitkeep
```

按操作系统复制对应的整个 `rhino-mcp-modeling` 文件夹到目标 skill 目录；MCP 注册、插件安装及 replay 命令写在包内 `SKILL.md`。Rhino 插件和程序同放在 `bin`，`models-logs` 与 `SKILL.md` 同级。ZIP 保留 macOS 程序的执行权限。打包不包含真实 `.env`、历史日志、源码、PDB 或构建缓存。

`dist` 是可重新生成的输出，每次 package 会替换同名目录和 ZIP；使用时复制到安装目录，避免把运行记录保存在构建输出里。以下开发命令仍以 `src` 为工作目录。

单独打包插件执行 `make package-plugin`：`.yak` 输出到 `dist/yak/`，并在 `.build/yak-package/` 保存本次构建，供 skill 打包使用，避免混入历史版本。已有对应平台构建和 Yak 包时，执行 `make package-assemble-windows` 或 `make package-assemble-macos`，直接使用 Makefile 中的 shell 命令复制白名单文件并生成 ZIP，无需 Go 打包程序。缺失输入文件、Yak 数量不为一个或压缩失败时保留旧发布包。

## 构建

Go 1.22+，仅标准库。`make build` 构建双平台和插件。`make build-windows` 构建 Windows amd64，并使用 UPX 压缩两个可执行文件；需要在构建机安装 UPX，可用 `UPX=/path/to/upx` 指定程序路径、用 `UPX_FLAGS=--best` 覆盖压缩参数。Windows PowerShell 入口也会压缩，可用 `-UpxPath` 和 `-UpxArgs` 指定 UPX 路径和参数：

```powershell
.\scripts\build.ps1 -UpxPath 'C:\Tools\upx.exe' -UpxArgs '--best'
go test ./...
```

`make build-macos` 仅构建 Apple Silicon ARM64 Mach-O、签名后，使用 macOS 自带的 `ditto --hfsCompression` 将两个可执行文件存为 APFS/HFS+ 透明压缩文件；系统读取时仍得到原始二进制内容。可单独压缩其他目录中的这两个文件：

```sh
make compress-macos MACOS_BIN_DIR=/path/to/rhino-mcp-modeling/bin
```

macOS `package-macos` 生成的 `dist/macos/rhino-mcp-modeling/` 文件夹中的二进制也会使用文件系统压缩。ZIP 不保存 APFS 压缩属性；下载后若要让解压出的文件继续使用 APFS/HFS+ 透明压缩，在支持该功能的卷上使用：

```sh
ditto --hfsCompression -x -k dist/macos/rhino-mcp-modeling-macos-arm64.zip /path/to/skill-parent
```

UPX 的 `--force-macos` 虽可压缩 Mach-O，但当前 UPX 已关闭 macOS 支持；本机试运行被系统终止，因此不用于 macOS 产物。

插件沿用原项目 RhinoCommon 8.19 与 net7.0，使用 AnyCPU 以兼容两个系统，用兼容 .NET SDK 构建：

```powershell
dotnet build .\plugin\RhinoMcpPlugin.csproj -c Release
dotnet run --project .\plugin\tests\ConfigTests.csproj
```

插件编译产物为 `plugin\bin\Release\net7.0\RhinoMcpPlugin.rhp`，通过 `make package-plugin` 封装为 `.yak` 后交付。使用 Rhino 自带的 `yak install <安装包绝对路径>` 安装，然后重启 Rhino；各平台命令见包内 `SKILL.md`。插件使用用户目录的持久 `config.json`，不依赖 `.env` 或当前工作目录。

其余基础命令：`make test`、`make plugin`、`make plugin-test`、`make config`、`make server`。可用 `DOTNET=/path/to/dotnet` 指定 SDK 命令；`config/server` 使用本机 Go 运行，两个平台均可执行。

## 配置 MCP server

当前 AI 应用的 MCP 配置使用实际绝对路径，server 不需要参数：

```json
{
    "command": "C:\\Skills\\rhino-mcp-modeling\\bin\\rhino-mcp-server.exe",
    "args": []
}
```

多组件产品先根据需求向用户展示总体方案和尺寸布局，再拆解组件、定义接口并用 `plan` 保存基准和有序 BOM。用 layout 检查总体空间，按 shape、fit 逐件独立建模和检查，最后通过 assembly 组装，完成 detail 和 verify 并对照最初需求验收。数据保存在 `models-logs/<model>.jsonl.plan.json`。`inspect` 分页查询对象与选择集。Python 通过 `mcp_result = json.dumps(data)` 返回结构化数据。`verify_assembly` 根据顶层对象的 model_id、part_id、instance_id 核对数量及有效性，重放使用记录时的清单快照。实体干涉与轴向尺寸可用 check_fit 核对，运动和复杂曲面配合仍需单独验证。具体参数见 [建模规范](skills/rhino-mcp-modeling/SKILL.md)。

`task_status` 和 `task_cancel` 使用日志请求 ID，插件保留最近 1024 条终态。排队任务在开始前检查超时和取消，运行中的 Rhino 代码不会强行中断。插件尝试为命令和脚本创建独立撤销记录，禁用撤销或已有记录时可能无法建立。失败后先检查现场和插件的撤销结果，禁止盲目撤销或重发。建模串行，ping、工具列表和任务控制不进入建模队列。

`script`、`exec`、`capture`、`inspect` 均可附带以下参数，`verify_assembly` 必须指定 journal.model。计划中的修改还需 stage 和 part，整体 layout / assembly 可省略 part。dependsOn 引用先前成功步骤 ID。

```json
{ "journal": { "model": "frame", "label": "创建支撑柱", "kind": "model" } }
```

它属于工具参数的一部分；实际 Python 放在 `script.code`。未指定 journal 时生成会话名称。服务端自动记录，调用方不需要包装器。完整规范见 [SKILL.md](skills/rhino-mcp-modeling/SKILL.md)。

开发环境可运行 `make test-workflow`。用 `make control MODEL=case01 ACTION=pause` 或 `make control MODEL=case01 ACTION=speed SECONDS_PER_STEP=0.6` 调节构建。控制已安装的 Skill 时将 RHINO_ROOT 指向实际安装目录。

### 3.5 分步建模与组件库

开始前用 `rhino-tool doctor` 核对 `workflow=true`。旧版 1056 可以连接，但不支持新增的单件验收、受保护特征和快照。先保存 .3dm，再建立会话。未保存的文档仅限当前会话，不能存档或跨会话核验。

1. 用 `plan` 保存需求，例如 `{"model":"case01","requirements":"内部容纳控制板且可拆盖"}`。给用户展示总体方案后可再传 `{"model":"case01","overview":"下壳承托电路板，上盖通过止口定位"}`。此时可读取草稿，尚不能开始建模。新建多件计划需要 requirements、overview、datum 和 parts，可以一次提交。旧计划可以继续读取。
2. 用 `project_status.workflow` 查看当前阶段。overview 表示待给出总体，breakdown 表示待拆件，modeling 表示分件建模。先基准后子件，先 shape 再 fit 和 detail。每个特征自动依赖本件的上一个有效特征。跨件尺寸 links 读取基准件 shape 参数。其他跨件接口仍显式提供 dependsOn。
3. 在 part-check 阶段对每件调用 `verify_part`，如 `{"journal":{"model":"case01","part":"P001"}}`。检查按计划数量、编号、几何有效性和已登记的修订执行。每件最新特征检查通过后才进入 assembly。重要配合仍用 check_fit 和尺寸断言复核。
4. 装配时使用 stage=assembly。涉及移动已登记实例时，按件传 part 和绝对定位脚本。整体装配步骤不得暗中移动已登记零件。装配后的 acceptance 阶段运行 verify_assembly，核对配合并回看最初需求。verified 表示记录中的验收流程完成，不能替代制造或运动验证。添加细节后需复查并重新装配。失效检查和装配用 replaces 指定旧步骤重新执行。
5. `rolled_back` 只接受新版插件确认的撤销。检查现场后可以重试。项目状态将其列入 rolledBackSteps，重放跳过该次失败。recoveredSteps 记录由后续成功修正明确替代的错误步骤。未确认的失败和超时仍阻止重放。不要仅根据错误文字判断恢复结果。

#### 逐步显示与控制

每个可见变化使用独立调用。多项已确定的新特征可用 `build_sequence` 提交 model 和 steps 数组。每项包含 part、stage、label、code，可选 parameters。支持 1 至 100 步 Python，stage 选 shape、fit 或 detail。每步独立记录、刷新和等待，遇错立即停止，保留已完成的 ID。不要整批重新执行。任意 Python 内部的循环不会自动拆开。Rhino 命令历史显示步骤编号、项目、阶段、零件和说明，序列与重放还显示总数和进度。

用 `build_control` 传 `{"model":"case01","action":"pause"}`。同一安装目录的另一个终端也可以随时控制正在运行的序列和重放。以下命令相对于 Skill 根目录，Windows 在可执行文件后加 .exe。

```sh
bin/rhino-tool control case01 status
bin/rhino-tool control case01 pause
bin/rhino-tool control case01 step
bin/rhino-tool control case01 speed 0.6
bin/rhino-tool control case01 resume
bin/rhino-tool control case01 reset
bin/rhino-tool control case01 stop
```

pause 在步骤之间暂停。step 只放行一步。resume 连续执行。stop 在下一步前结束当前序列，核查已完成步骤后先 resume，再仅提交尚未执行的部分。暂停中的独立建模调用会立即返回提示，需要放行后重新提交。控制设置按项目保存。speed 的 seconds 表示间隔秒数，reset 恢复默认 0.3 秒。明确传入的 replay --step 优先。运行中的 Rhino 脚本不会被强制中断。

#### 组件快照与跨项目复用

- 使用独立 Python 脚本，通过 `mcp_model_id`、`mcp_part_id` 和 `mcp_params_json` 读取目标编号与参数，避免硬编码项目名。实例编号仍由脚本稳定生成。修改已登记零件时使用 Python，在文档中保留成品标签。普通宏不具备相同的版本保护。
- inspect 绑定原文件后，用 `component_library` 传 `{"action":"snapshot","model":"case01","part":"P001"}`。要求修订匹配、日志可重放。文件在 `models-logs/library/项目/零件/版本摘要/`，包括 model.3dm、manifest.json、build.py 和 parameters.json。后续特征文件带序号。几何导出最多 16 MiB，保留世界坐标、标签和单位，嵌套 Block 展开为几何，不保留完整图层和材质结构。
- 用 action=list 查询版本。恢复时先用 action=preview，传源 model、part、version、从 0 开始的 index。跨项目复用再指定 targetModel、targetPart，目标需要先保存计划。替换已有特征时显式传 replace 步骤 ID。检查源代码、外部依赖、标签、目标和单位，确认脚本适用于当前项目后，用相同参数改为 action=apply 并传 applyDigest。每次只执行一个审阅过的 Python 特征，后续特征逐项预览。3dm 保留作独立几何备份。执行前核对摘要，执行后重新验收。

### 3.4 组件依赖和联动尺寸

先建基准件，再建子件。每个组件保留一个参数化脚本。已有基准步骤时，系统自动把最近成功的基准建模步骤加入子件依赖。其他接口、定位步骤和辅助几何仍用 `dependsOn` 声明。旧日志仅读取时按当时已有步骤与当前 BOM 补算，不会改写源文件。若先建子件，系统无法推断未来的基准步骤。

子件的 `links` 用基准件参数计算尺寸，每项等于 `offset` 加上各项参数乘系数的和。下面的横梁宽度等于框架宽度减去两倍板厚。

```json
{"model":"frame01","requirements":"横梁匹配框架内宽","overview":"两侧等厚，横梁居中安装","datum":"XY","parts":[
  {"id":"frame","name":"框架","quantity":1},
  {"id":"beam","name":"横梁","quantity":1,"base":"frame","fit":"贴合内壁",
   "links":{"width":{"terms":[{"parameter":"width","factor":1},{"parameter":"thickness","factor":-2}]}}}
]}
```

- 框架参数为 `width=1200, thickness=18` 时，横梁脚本首次传入 `width=1164`。缺少基准参数或数值不符会在发送前报错。已经建模的组件更换 base 或 links 时使用新项目，避免历史步骤改变含义。
- 框架宽度改成 1300 后，重建预览的 `linkedDimensions` 预测已建横梁宽度 1264。核对预览后按依赖顺序逐件重建。子件可传原参数触发刷新，检查 `after` 和摘要再应用。联动仅计算数值，不执行公式脚本。
- `project_status.assemblyCheck` 记录整机清单检查状态。missing、failed 或 recheck 时需重新核对。passed 只表示上次清单检查通过，仍要检查实际配合与干涉。失败的 inspect 和 capture 归入 failedObservations，保留日志并从重放中跳过。
- 建模前保存 .3dm 并建立新连接。同一 model 的建模和验收记录绑定原文件、单位和容差。没有文件标识时只支持同一文档会话。完整重放可选择新目标文档，运行前核对目标和已有几何。
- `doctor` 中 componentRollback 为 true 的插件会在参数化脚本失败且仍持有本次独立撤销记录时尝试回滚。即使提示撤销成功，也要复查几何和版本。外部文件、网络操作、未受保护的普通脚本和宏不在回滚范围内。超时先查 task_status，禁止盲目重复执行或撤销。

### 3.3 项目续建与诊断

运行 `make doctor` 或 `bin/rhino-tool doctor`，检查配置、HTTP 认证、协议、插件版本和活动文档，不执行脚本。老插件未报告版本时显示 unknown。开发目录要使用已安装的连接配置时，指定 `RHINO_ROOT="$HOME/.codex/skills/rhino-mcp-modeling" make doctor`。

`project_status` 接收 `{"model":"case01"}`，离线列出参数化步骤、参数、未解决或失效的步骤。加 `"live":true` 可只读核对各零件的最近修订。replayReady 只反映重放计划可用性。

先保存 .3dm 再绑定新版插件。已保存文档中带 part 的参数化建模脚本必须生成对应 model_id 与 part_id 的对象。每个零件采用一个可独立重建的脚本。成功后插件将最新步骤号和几何指纹写入文档字符串 RhinoMCP.Revisions，需随文档保存。没有自动存盘或备份。重新打开同一主机同一路径的文件后，先用 project_status 的 live 模式绑定，再预览和执行 rebuild。应用时检查路径摘要、单位、容差、步骤标记和对象指纹。路径变化、历史副本、缺失标签或几何变化可能阻止操作。指纹覆盖标记对象与 Block 子几何，不能检测全部外部状态。旧插件、未保存文件及旧日志仍限定原会话。独立 Replay 仅重放几何操作，不将目标文件接管为源项目。

重放按显式依赖排序，建模替代步骤继承原步骤位置，检查仍保留在执行位置。替代要求相同工具、kind 和零件，check_fit 还需匹配实例对和测量模式。上游步骤被替代后，下游参数化 rebuild 自动解析最新依赖，可使用原参数刷新；失效检查需重新执行。BOM 的 base 从 3.4 起也参与依赖推导。

### 局部重建与干涉检查

- `check_fit` 按 journal.model、first 和 second 定位两个唯一实例。对闭合 Brep、挤出和 Block 的实体副本做布尔相交，支持选填世界轴向包围盒间距或中心偏移约束。最多检查 4096 对子实体。相交体积大于零或尺寸超差会阻止重放；布尔失败、开放几何及不支持类型不会当作合格。结果不代表全行程无干涉。
- `script.parameters` 登记可独立重建的 Python 零件参数。使用 `json.loads(mcp_params_json)` 读取。调用 `rebuild` 提交 model、step、parameters 预览影响。核对脚本和尺寸后带上 applyDigest 执行，写入替代步骤。摘要绑定 BOM、日志及变更参数，需绑定并通过原文档校验。仅执行指定脚本，用户手动修改的几何需脚本另行校验。
- 装配核对和配合检查会自动引用有效参数化步骤。修改后重新核对并替代失效检查。完整示例见 [Skill](skills/rhino-mcp-modeling/SKILL.md)。局域网沿用 HTTP 和 Bearer，默认开启，按需设 allowLan 为 false 关闭。

### 截图

插件通过 Rhino 原生 ScreenCaptureToFile 读取当前视口 PNG，清理临时文件。Go 端解码、按原比例缩放并居中补透明边，默认 1200×900。原图最多 4000 万像素，单边不超过 16384；输出单边 1–4096，最多 1600 万像素。损坏或全透明输出会报错。纯黑或纯白画面仍需人工判断。

截图 HTTP 响应上限为 128 MiB（包含 Base64 与 JSON），其他操作维持 24 MiB；超限明确报错，不静默截断或自动重发。若出现全透明截图错误，需要在 Rhino 所在机器检查 `ScreenCaptureToFile` 手动执行结果及当前视口显示模式。

## 独立工具

实时建模和独立重放默认在相邻操作间保留至少 0.3 秒。Go 客户端在收到上一步结果后计时，下一步发出前只等待剩余时间。首次调用、最后一步结束后及任务控制无额外延时。每个可见变化拆成一次调用，Python 在每步结束时刷新视图。单个脚本内的操作不会自动分段。重放可用 `--step` 调整间隔。

```powershell
.\.build\windows\rhino-tool.exe config
.\.build\windows\rhino-tool.exe replay --model frame --dry-run
.\.build\windows\rhino-tool.exe replay --model frame --step 0.3
.\.build\windows\rhino-tool.exe replay --log C:\Models\frame.jsonl --from STEP_ID
```

macOS 开发产物使用 `./.build/macos/rhino-tool`，参数相同；发布包使用 `bin/rhino-tool`。对应 server 没有 `.exe` 后缀。

`config` 只显示配置来源、端点和日志目录，不显示 token、不修改 Rhino。`replay` 直接使用共享 HTTP 传输调用插件；仅有 tool 和配置即可重放，无须运行 MCP server。

输出统一在 `SKILL.md` 旁的 `models-logs`：源码项目为 `src/skills/rhino-mcp-modeling/models-logs`，发布包为 `rhino-mcp-modeling/models-logs`。`config` 会显示实际绝对路径。

- `<model>.jsonl`：先同步写入请求，再执行并追加 `ok/error/uncertain` 结果。
- `<model>.jsonl.artifacts/`：普通截图，日志只记录路径和 SHA-256。
- `<model>.jsonl.replay-artifacts/`：重放截图，以每次运行 ID 区分。
- `<model>.jsonl.last-replay.json`：最近一次重放状态、最后步骤和完成数。

重放先校验全日志、显式依赖和替代关系，再核对已记录的单位和容差。旧日志没有环境字段时需自行核对。被替代步骤的依赖项必须重建，写操作失败或未知状态不能通过 `--from` 跳过；源记录不被重写。请求超时或响应中断不自动重发。模型操作失败后需检查实际几何，再使用带 `journal.replaces` 的自包含修正。

## Rhino 实机回归

先运行 `make doctor` 查看 containmentCheck。旧版插件可能将完全包覆判为通过，不能用其零体积报告排除干涉。新版还会区分完全重合和边界不相交的包覆。对布尔结果为空且边界交线未解决的情况，报告无法确认。

使用已安装的 Skill 连接配置运行以下命令。测试需要有活动文档的 Rhino，会在 Rhino 主机上创建并重新打开临时 .3dm，结束时删除临时文件；不会对活动文档建模。该命令独立于 make check。

```sh
RHINO_ROOT="$HOME/.codex/skills/rhino-mcp-modeling" make test-live
```

测试普通 Brep、Block、保存与重新打开、几何变化检测，以及间隙、超差、接触、局部穿透、正反向包覆、重合与包围盒重叠但实体分离。旧插件未修复时测试应失败。

## 验证范围

运行 `make check` 执行 Go 测试、`go vet`、插件配置测试和 Release 插件编译。截图回归覆盖空透明图、末尾单个可见像素、不透明黑图、损坏 PNG、像素上限、大于旧 24 MiB 限制的响应、超限报错，以及截图失败后的日志和重放停止行为。测试使用模拟 HTTP 插件，实际 Rhino 视口捕获仍需安装新插件后验证。

Go 测试使用模拟插件、真实 MCP server 进程以及独立 tool，覆盖配置优先级、请求先落盘、截图、旧 JSONL、失败停止和移走 server 后重放。插件配置测试不依赖 Rhino，覆盖持久化、并发生成、路径查找和配置解析。Windows Rhino 9.2 已对临时文档完成单独实测。验证新安装包时请在插件重启后运行 make test-live。
