# Rhino 8 插件

3.3 客户端可用 doctor 查询版本和 partRevision 能力。有路径的文档可使用 run_component 保存最新零件修订。check_revision 在 UI 线程检查文件路径、修订和标记对象指纹，不修改几何。保存 .3dm 后再关闭 Rhino，确保修订随文件保存。

源码从本项目原 Plugin 整理而来，保留 HTTP /mcp/v2、Bearer token、UI 线程串行执行和视口截图。

- 构建：在 src 执行 `make plugin` 或 `dotnet build plugin/RhinoMcpPlugin.csproj -c Release`。
- 配置测试：`make plugin-test`，无需安装 Rhino。
- 输出：`bin/Release/net7.0/RhinoMcpPlugin.rhp`。
- 程序集为 AnyCPU，供 Windows x64 和 macOS Intel/Apple Silicon 的 Rhino 8 使用。两个平台的 skill 发布包均通过 `bin/*.yak` 交付插件，`.rhp` 和依赖清单封装在 `.yak` 内部。
- 启动：用户 `.rhino-mcp/config.json` → 已退出实例的旧端点 → 生成端口/token。缺少或无法读取 `config.json` 时自动走兜底，不阻止插件加载；首次结果持久化，当前进程单独发布发现文件。
- 已有端口冲突时，临时端口使用新 token，原持久配置保留。关闭时清理进程文件，不删除 config.json。

默认开启局域网监听，未配置 allowLan 时同样开启。设置 allowLan 为 false 后重启可限制为本机。配置损坏或读取失败时仅监听本机。配置实现位于 EndpointConfiguration.cs；全套使用及配置细节见上级 README。

## Yak 打包

在 `src` 目录执行 `make package-plugin`，使用根目录的 `yak` 重新编译并打包 Release `.rhp` 和 `.deps.json`，输出到 `dist/yak/`。插件程序集版本在构建时自动生成，格式为 `yyyy.M.d.Hmm`；`plugin/manifest.yml` 的版本由 Yak 从程序集自动读取，作者字段沿用程序集的 Company 名称。

`make package-windows`、`make package-macos` 和 `make package` 会自动执行 Yak 打包，将本次生成的 `.yak` 放入对应 skill 文件夹和 ZIP 的 `bin/` 下。`.build/yak-package/` 只保存本次生成的安装包，历史版本不会混入 skill 压缩包。

默认 `YAK_PLATFORM=any`，供 Windows/macOS 的 Rhino 8 .NET 模式使用；最低 Rhino 版本由 Yak 根据程序集引用自动识别。可通过 `YAK=/absolute/path/to/yak`、`YAK_PLATFORM=win` 或 `YAK_PLATFORM=mac` 覆盖工具路径和平台。

当前根目录提供的 macOS ARM64 Yak 使用 .NET 8。Makefile 优先使用环境变量 `DOTNET_ROOT`，未设置时从 `dotnet --list-runtimes` 定位 .NET 8，也可设置 `YAK_DOTNET_ROOT=/path/to/dotnet`；不会改变编译插件所用的 `DOTNET`。打包在临时目录中进行，仅包含 manifest、插件和 deps.json，不包含源码、PDB、配置或 Go 程序，也不会发布到 Yak 服务器。

打包格式参考 [Rhino 官方 Yak 插件打包文档](https://developer.rhino3d.com/en/guides/yak/creating-a-rhino-plugin-package/)。

### 参数化失败恢复

健康接口的 componentRollback 标识参数化脚本回滚能力。run_feature、run_component 和 run_parametric 在独立撤销记录内失败时，检查活动文档和撤销序号，并添加本次操作的撤销标记。仅在记录成功关闭、序号连续且没有其他记录活动时调用一次 Undo。仅收到标记回调才报告已确认，其他情形需检查现场。此机制不保证恢复脚本的外部副作用。未登记的普通脚本和宏不自动撤销。

### 3.5 工作流程

1132 的健康检查与文档绑定均返回 workflow=true。verify_part 核对零件实例和有效性，snapshot_part 在修订核验后导出独立 3dm。run_feature 用于已保存文档中的非参数化 Python 特征。脚本可读取 mcp_model_id 和 mcp_part_id。进度显示在 Rhino 命令历史，几何操作完成后刷新视图。出现错误时，只有确认撤销标记且受保护组件指纹恢复才返回 rolledBack=true。客户端不解析错误文本推断恢复。
