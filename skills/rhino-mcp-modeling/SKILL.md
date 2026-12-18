---
name: rhino-mcp-modeling
description: 安装和配置 Rhino MCP 插件与连接，并通过 Rhino MCP server 在 Windows 或 macOS Rhino 8 中分析组件、规划 BOM、分件建模、装配、检查和重放几何操作。
---

# Rhino 建模

## 1. 建模规范

- 先确认活动文档、单位、现有几何和用户目标。默认毫米；选中部件解析成唯一稳定名称后再修改，重放不依赖选择集、临时 GUID 或 Python 全局状态。
- 实时建模和重放默认在上一步完成后至少留出 0.3 秒显示结果。每个希望用户看到的变化单独调用工具，逐件生成、逐件定位，Python 每步结束调用 `doc.Views.Redraw()`。禁止在 Rhino UI 线程用 sleep 等待。不要将多个可见步骤合并到一个脚本或宏中。
- 一次工具调用只改变一个特征或一个部件。孔、柱、紧固件分别推进。先构建并检查有效性、闭合性及布尔结果数量，再按名称替换目标，不清空整个文档。
- 需要重复运行时，从已记录的原始基准重建，不能累计缩放或平移。共用 helper 或几何快照必须由可重放的 setup 保存，后续检查版本/哈希和前置几何。
- 实际器件、安装孔和壁厚不随整体比例任意变化。先建立清晰主形，控制点按形状需要增加；简化曲面后检查偏差和连续性。
- 审阅期间保留独立可编辑部件。用户确认后才合并应成为同一打印件的部分；运动件、采购件及参考体保持分离。局部修改原有单件不算与其他部件合并。
- 在薄壁、承力连接或姿态变化后，检查孔槽配合、实体干涉、脚垫接触及必要运动位置。功能打印可注明 PETG 假设，保留合理根部过渡和连续受力截面；几何通过不等于强度、全行程或实物验证。
- `script` 用于 Python/RhinoCommon 建模；`exec` 仅用于完整非交互宏；`capture` 只在有具体视觉问题时使用。全黑截图不作验证证据，不能假设 Python `print` 会随 MCP 返回，数值检查用断言。
- 失败或超时后先检查现场，再修正；不盲目重复动作。操作说明和尺寸变化同步写入任务 Markdown。

### 多组件建模的四个阶段

新产品按以下顺序推进。修改已有产品先用 `inspect` 和 `plan` 读取现场与原计划，保留编号和已确定的设计，只复查受影响的阶段。简单单件可省略组件清单和装配。

#### 1. 根据需求给出总体方案

首次修改几何前，先向用户展示整机方案。用简短文字配尺寸表或布局草图说明用途、总体长宽高、外形比例、功能区相对位置、操作方式和安装空间。区分用户指定尺寸、推算值和待确认项。描述一项可验证的整机目标，例如盖子打开后能否取出内部器件。此时保持在整机层面，不先生成完整实体再切件。

沿用已确定的设计决策。若缺失信息会改变总体布局、运动方式、拆装或制造可行性，先与用户确认。其余假设明确标注，需求清楚时可继续。

#### 2. 拆解组件并定义接口

- 按整机、子组件、零件列出组件树。区分自制件、采购件、标准件、参考体和零件自身特征。孔和一体成型的安装柱归母件，独立螺钉单列。记录编号、数量、材料和尺寸来源。未实测采购件用占位体并标明。
- 确定单位、整机原点、各件局部原点和方向、基准面、装配轴、分件面、共同孔位、间隙、运动范围、装入顺序和工具空间。把总体方案、接口表、假设和各阶段检查结果写入任务 Markdown。
- 用 `plan` 保存有序 BOM。第一件是基准件，其余用 `base` 指向前面的零件，`fit` 写明配合方式和验证标准，额外配合关系写入接口表。再用 `layout` 将总体方案落实为骨架、包络和占位，检查空间、运动和装配路径。参考物与成品分层，辅助物不写成品标签。

#### 3. 单独构建并检查组件

按依赖顺序逐件完成 `shape`、`fit`。先在局部坐标中生成主形、壁厚、孔位和配合面，再检查关键尺寸、有效性及必要的闭合性。每件应能从参数和接口基准单独重建，不依赖相邻成品的临时 GUID 或当前选择集。每次只改一个零件或特征，按编号分层。重复件只定义一次，优先复用 Block 实例。单件未通过时先修正该件。

#### 4. 组装并验收

- 通过 `assembly` 先试装子组件，再按基准定位整机。用从局部到整机的绝对变换，保留独立可编辑的零件。参数化脚本应能重建相同装配姿态。已登记修订的实例若要移动，通过该件的参数化重建应用定位参数，避免直接移动导致修订失配。爆炸图另存姿态，恢复装配位置后再验证。
- 检查轴线、接触、间隙、干涉、装配路径和运动极限。试装后补 `detail` 细节，再做 `verify`。用 `verify_assembly` 核对数量与几何有效性，用 `check_fit` 或 Python 断言验证实际接口。最后对照第一阶段复核外形尺寸、使用空间与整机目标，列出已验证结果、假设与未验证项。

保存计划的工具参数示例：

```json
{"model":"case01","requirements":"容纳电路板并能拆盖","overview":"下壳支撑，上盖止口定位","datum":"mm，底面中心为原点，+Z 向上","parts":[{"id":"P001","name":"壳体","quantity":1},{"id":"P002","name":"上盖","quantity":1,"base":"P001","fit":"止口定位，按接口表检查周向间隙"}]}
```

只传 `{"model":"case01"}` 读取计划。计划在 `models-logs/case01.jsonl.plan.json`。更新时提交完整清单，不能移除已有日志引用的零件。编号使用字母或数字开头，其余只用英文字母、数字、下划线、短横线，最多 100 字符。

- 每个成品实例使用一个顶层 Rhino 对象或 Block 实例。在对象属性写 UserText `model_id=case01`、`part_id=P002`、`instance_id=P002-001`。多实体零件用一个 Block 包装，标签写在实例上。替换对象时保留标签。辅助体不写 `model_id`。
- 计划模型的修改写 `journal.model`、`part`、`stage`，整体 layout / assembly 可省略 part。步骤依赖用 `dependsOn` 填此前返回的真实步骤 ID，不能填零件编号。替换上游步骤后重新建立依赖步骤，不能跳过失效依赖。示例：

```json
{"model":"case01","part":"P002","stage":"fit","label":"按壳体止口生成上盖","kind":"model","dependsOn":["实际前置步骤ID"]}
```

- `inspect` 接收可选 `part`、`selected`、`offset`，每页 100 个对象，`more=true` 时继续翻页。核对文档、单位和容差后再修改。Rhino 的 .NET 数值先用 int 或 float 转成 Python 数值，避免 UInt32 等对象无法序列化。Python 用 `import json` 和 `mcp_result = json.dumps(data)` 返回结构化结果，最长 262144 字符。不要依赖 print。
- `verify_assembly` 传 `{"journal":{"model":"case01","label":"核对整机清单"}}`，按模型标签检查缺件、未知件、重复实例和无效几何，日志保存当次预期数量。未标记对象不参与核对。失败后修复并重查，明确替代失效检查。
- 超时用 `task_status` 传 `{"id":"请求ID"}` 查询，`task_cancel` 只能取消插件排队中的请求。running 不可强行中断。completed 仍需检查几何。失败时保留现场，先确认撤销记录归属，不能盲目 Undo。

### 向 KeyShot 交付 CPU/GPU 渲染模型

- 用户要求 KeyShot GPU 渲染时，保留 Rhino 原始 Brep/NURBS 与组件参数，另行导出三角网格渲染副本。KeyShot Studio 2025 GPU 模式不支持纯 NURBS 几何。CPU 模式仍可以使用曲面模型。
- 在 RhinoCommon 中可用 Mesh.CreateFromBrep 对副本按各成品实例离散化。根据模型尺寸、曲率和渲染分辨率选择网格精度。检查有效性、法线方向、三角化结果和应闭合实体的闭合性。保留硬边、曲面外形、单位、稳定零件编号、装配变换、对象颜色及材质。重复实例和 Block 在导出时需保留实例关系或按正确世界坐标展开。不要依赖传输后的网格标签去覆盖原有 CAD。
- 文件导出后重新读取，核对网格、组件数量、包围盒、单位和材质。KeyShot 导入后还需核对三角形数量、每件的可见性及方向，并检查相机与基准面。Rhino 通常 Z 向上，KeyShot 的具体导入配置可能需要将 Z 转换为 Y 向上；只在确认方向有误时执行实际模型变换。优先用 keyshot-mcp Skill 管理后续导入、GPU 预览和渲染。若切换 GPU 后连接超时，先检查现有任务及场景，避免重复导入。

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

### 继续已有项目

1. 调用 `project_status`，传 `{"model":"case01"}` 即可离线读取最近的有效参数化步骤、参数、失效依赖 staleSteps 和未解决步骤 unresolvedSteps。replayReady 仅表示日志能生成重放计划，不能证明模型合格。
2. 需要跨会话修改时，先保存 .3dm，再开启 MCP 会话，使用配套插件。为每件保留一个独立的参数化重建脚本，按 model_id、part_id 和 instance_id 标记对象。首次建模和每次修改后保存原文件，确保文档内 RhinoMCP.Revisions 标记一起保存。不要自行覆盖用户文件。
3. 重新打开原文件后传 `{"model":"case01","live":true}`。matched 表示记录与现场一致；unverified 或 document-mismatch 时检查路径、单位、容差、手工修改和保存状态。session-only 表示旧版或未保存文档，不能跨会话重建。untracked 表示没有可验证的参数化步骤。不要绕过校验。项目移动或另存为后需重新建立基准。
4. 上游修改后，staleSteps 同时列出直接和间接失效步骤，先重建最近的上游，再逐级预览下游。rebuild 会将显式依赖解析到当前版本；仅依赖有变化时也可提交原数值重新生成。重新执行失效的检查。replaces 仅可用于相同工具、kind 和零件，check_fit 还要求相同实例对、轴和测量模式。无法证明可替代时保留原记录并报告。
5. 连接故障先运行 `bin/rhino-tool doctor`（Windows 加 .exe）。它只检查认证和活动文档，旧插件可能显示 unknown。不要输出票据或令牌。

### 配合检查与参数化局部修改

先用 `inspect` 核对文档、对象名和实例标签，针对安装接口逐对调用 `check_fit`。只传 first、second、journal 时检查实体穿透。下例同时检查第二个实例在世界 Z 轴正向相对于第一个实例的包围盒间距，示例数值仅用于说明，实际用设计值和当前文档单位。

```json
{"first":"P001-001","second":"P002-001","axis":"z","mode":"gap","expected":0.3,"tolerance":0.05,"journal":{"model":"case01","label":"检查上下盖间距与实体穿透"}}
```

- `gap` 为第二个包围盒的最小坐标减第一个的最大坐标，`center` 为第二个中心坐标减第一个。axis 可取 x/y/z。四个测量字段成组提供。包围盒间距不能代替曲面最短距离、孔轴同心度或装配运动检查。
- 支持闭合 Brep、实体挤出及由它们组成的 Block。先用 doctor 确认 containmentCheck 为 true。旧版可能漏报完全包覆，不能仅凭其零体积结果判定无干涉。仅在几何副本上计算。报告的 summedIntersectionVolume 是各实体对相交体积之和，单位为文档长度单位的三次方。体积大于零或尺寸超差会令检查失败。开放曲面、不支持的几何或布尔失败应报告无法确认，不能算通过。
- 需要反复修改的零件使用 `script.parameters` 传非空数值字典，例如 `{"width":60,"wall":2.5}`。Python 中用 `import json` 和 `p = json.loads(mcp_params_json)` 取值。先检查参数范围，按固定基准构造并验证新几何，再按唯一对象名替换或首次创建。保留实例标签。只为可独立重复执行的单件 Python 脚本登记参数，填写 journal.model、part 和 stage。记录返回的步骤 ID。
- 修改前先绑定原文档。调用 `rebuild` 预览，参数如 `{"model":"case01","step":"实际步骤ID","parameters":{"wall":3}}`。预览不会执行 Rhino 代码。核对 code、before、after、reviewParts、reviewSteps，确认只影响预期几何。存在未授权改动或可疑脚本时停止。
- 确认变更属于用户要求后，原样提交相同参数并增加 `applyDigest`，值取预览的 digest。计划、参数或日志变化后重新预览。摘要不检测人工改动的几何，脚本自身必须检查基准。执行只重跑指定脚本，成功后替代原步骤。涉及其他零件的调整逐件处理，不能批量重放任意脚本。
- 复查受影响的接口，重做依赖旧步骤的修改与检查，在新步骤中用 replaces 指明对应旧 ID。装配与配合检查自动依赖当时的有效参数化步骤。最后运行 replay --dry-run，确认无失效依赖后交付。脚本运行失败或状态未知时先检查现场。

## 2. 安装、配置与调用

交付根目录就是本 `SKILL.md` 所在的 `rhino-mcp-modeling` 文件夹。以下路径均相对此目录，调用前解析为本机绝对路径，不依赖终端工作目录：

| 文件 | 用途 |
| --- | --- |
| Windows：`bin/rhino-mcp-server.exe`；macOS：`bin/rhino-mcp-server` | MCP stdio server |
| Windows：`bin/rhino-tool.exe`；macOS：`bin/rhino-tool` | 独立 config / replay 工具 |
| `bin/rhinomcpplugin-*.yak` | Rhino 插件的 Yak 安装包，Windows/macOS 压缩包均包含 |
| `.env.example` | 兼容 MCP server 的配置模板；Rhino 插件不读取 `.env` |

### 安装和初始化对话流程

用户说“安装 Rhino MCP 插件”“设置 Rhino MCP”“初始化 Rhino MCP 插件配置”或意思相近时，第一问必须是：“Rhino 与当前运行本 skill/MCP server 的软件是同一台电脑，还是不同电脑？”。在得到回答前，不安装、不读取配置，也不同时询问其他信息。

后续按以下顺序进行，并且每一轮只问一个问题，等待回答后再问下一项；不要一次向用户索取安装状态、重启状态、配置内容和地址：

1. 先根据第一问选择安装位置。必须使用当前 skill `bin/` 下唯一的 `rhinomcpplugin-*.yak`，不要安装散装 `.rhp`；缺失或存在多个候选时停止并明确报告。
2. 同一台电脑：解析 `.yak` 的实际绝对路径和本机 Rhino Yak 路径，然后执行安装。
3. 不同电脑：这一轮只询问 Rhino 8 的安装目录，要求提供包含 `System` 子目录的根目录，例如 `C:\Program Files\Rhino 8`。收到后，下一轮只询问准备把 `.yak` 放到 Windows 电脑的哪个目录。不得假定 Rhino 安装位置、用户目录、下载目录或盘符。
4. 收齐两个目录后，从当前 skill `bin/` 解析 `.yak` 的实际文件名，用用户提供的路径拼出完整 PowerShell 命令：`& "<Rhino安装目录>\System\Yak.exe" install "<Yak放置目录>\<实际Yak文件名>"`。命令中不得保留“实际路径”等占位符；路径必须加引号。给出复制 `.yak` 的来源绝对路径及最终命令，然后只询问命令执行后是否显示安装成功。
5. 安装成功后只询问“Rhino 是否已经完全退出并重启？”。用户确认前不继续读取配置。Rhino 需要 8.19 或更新版本。
6. 同一台电脑且已重启：不要让用户复制配置。自行运行 `bin/rhino-tool config`，读取用户目录 `.rhino-mcp/plugin-port-*.json` 或 `.rhino-mcp/config.json`，随后用带 token 的 `/health` 检查连接；输出中不得显示 token。
7. 插件默认监听局域网，HTTP 未加密，仅在可信网络使用。不同电脑时先核对 Rhino 启动日志中的局域网地址。若只有回环地址，检查 Rhino 主机的 `.rhino-mcp/config.json` 是否损坏或显式设置了 `"allowLan":false`。需要直连时保留 port、token，修复配置并将 false 改为 true 后重启 Rhino。允许的远端来源为 10.x.x.x、172.16.x.x 至 172.31.x.x 和 192.168.x.x。
8. 引导用户在客户端本机通过受保护方式将地址、端口和 token 写入 skill 根目录 `.env`，参照 `.env.example`。不要在对话中请求或显示 token。设置 MCP 进程环境变量 `RHINO_CONNECTION=remote`，并以相同环境调用工具验证配置和健康状态。不要改名或删除本地配置。

Windows 包为 x64；macOS 程序为 ARM64，仅支持 Apple Silicon。插件为 AnyCPU，以 `.yak` 安装包交付。安装命令如下，将包路径替换为 `bin/` 中解析出的绝对路径：

Windows PowerShell 命令结构（交互流程中必须先收集两个目录，再替换成完整实际路径）：
```powershell
& "<Rhino安装目录>\System\Yak.exe" install "<Yak放置目录>\<实际Yak文件名>"
```

macOS 终端：
```sh
"/Applications/Rhino 8.app/Contents/Resources/bin/yak" install "/实际路径/rhinomcpplugin-<yyyy.M.d.Hmm>-rh8_19-any.yak"
```

安装方式见 [Yak 官方命令说明](https://developer.rhino3d.com/guides/yak/yak-cli-reference/)。插件只使用 Rhino 所在机器用户目录的 `.rhino-mcp/config.json`，缺少或无效时自动生成端口和随机 token。

保持整个 skill 文件夹一起移动；程序自动从 `bin` 定位根目录，非标准位置可设置 `RHINO_ROOT`。直接将 MCP server 注册到当前 AI 应用，无需额外 MCP client 程序。假设 skill 位于 `C:\Skills\rhino-mcp-modeling`：

```json
{"command":"C:\\Skills\\rhino-mcp-modeling\\bin\\rhino-mcp-server.exe","args":[]}
```

macOS 配置示例（将用户名和目录替换为实际绝对路径，JSON 中不使用 `~`）：

```json
{"command":"/Users/you/Skills/rhino-mcp-modeling/bin/rhino-mcp-server","args":[]}
```

默认 auto 的配置读取顺序为先用户目录 `.rhino-mcp/plugin-port-*.json`（实例候选），其次同目录 `config.json`（持久化 port/token），均不存在时再读交付根目录 `.env`。用户目录在 Windows 为 `%USERPROFILE%`，macOS 为 `$HOME`。本地配置固定连接 127.0.0.1；可设进程环境变量 RHINO_CONNECTION=local 只读本地，或 remote 只读 .env。损坏或失联的本地配置不能自动切换到远端。

插件启动只使用 `config.json`；没有或无法读取时可迁移已退出实例的端点配置，都没有则生成端口和随机 token。首次启动将最终配置持久化，并发布当前实例端点。端口冲突时使用临时端口/新 token，不覆盖已有持久配置；正常退出删除实例文件，保留 `config.json`。修改持久配置后重启 Rhino。

插件配置使用用户目录 `.rhino-mcp/config.json` 中的 `port` 和至少 32 字符的 `token`；缺少或无效时由插件自动生成兜底配置。Windows 用 `& '<skill绝对路径>\bin\rhino-tool.exe' config`，macOS 用 `'<skill绝对路径>/bin/rhino-tool' config` 查看命中路径，不显示 token。

新版插件和 Go 程序必须配套更新。多实例先用 `rhino-tool config` 查 pid，设置进程环境变量 `RHINO_INSTANCE_PID` 后启动 server 或 replay。会话固定绑定实例、文档、单位和容差。需要切换时先确认目标并重新启动 MCP 会话。

通过已注册的 `script` 工具直接发送代码，`journal` 字段指定模型、步骤说明与类型。例如工具参数：

```json
{
  "lang":"python",
  "code":"import Rhino\ndoc=Rhino.RhinoDoc.ActiveDoc\nassert doc is not None",
  "journal":{"model":"frame","label":"检查活动文档","kind":"check"}
}
```

script、exec、inspect、capture、check_fit、verify_part 和 verify_assembly 支持 `journal`；`kind` 为 `model/check/view`，可补充 `note` 和 `replaces`。不传时生成会话日志。旧客户端的 `_meta["rhino-mcp/journal"]` 仍兼容，两种方式不要同时传。服务端先持久化 request 再执行，随后记录结果；无需另写记录脚本或重复调用。

本 skill 的 `scripts/inspect.py` 可读取后作为 `script.code` 发送，不要把本机文件路径误当成 Rhino 主机路径。

## 3. Replay

记录固定输出到本 `SKILL.md` 同目录的 `models-logs\<model>.jsonl`，项目源码布局和发布包均遵循此规则。项目中为 `src/skills/rhino-mcp-modeling/models-logs`，发布包中为 `rhino-mcp-modeling/models-logs`。同一模型沿用同一名称；截图独立保存在 `.artifacts` 文件夹。不要改写历史行。

```powershell
$tool = 'C:\Skills\rhino-mcp-modeling\bin\rhino-tool.exe' # 替换为本 skill 的实际路径
& $tool replay --model frame --dry-run
& $tool replay --model frame --step 0.3
& $tool replay --log C:\Models\frame.jsonl --from STEP_ID
```

macOS 同等命令：

```sh
tool='/Users/you/Skills/rhino-mcp-modeling/bin/rhino-tool'
"$tool" replay --model frame --dry-run
"$tool" replay --model frame --step 0.3
"$tool" replay --log /Users/you/Models/frame.jsonl --from STEP_ID
```

tool 直接通过插件 HTTP 协议顺序执行，不启动 MCP server 或 MCP client。默认每步完成后间隔 0.3 秒；重放不追加源建模日志，截图和最近结果仍写入本 skill 的 `models-logs`。

先校验完整日志，再使用 `--from` 选择有效步骤；必须有完整 setup 或已核对的现场基准。不能跳过未解决的 `error/uncertain/pending`。成功且自包含的修正可用 `journal.replaces=["旧步骤ID"]` 替代先前步骤，不能仅为校验通过而标记替代。

只自动重试确定的连接失败或端点未就绪。超时、响应中断或脚本失败时停止，检查实际模型后再决定继续。发现 `.lock` 时，确认原进程和 Rhino 操作都已结束后才处理锁文件。
