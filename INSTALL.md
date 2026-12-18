# 安装说明 / Installation

## 中文

升级前保留原有 models-logs 和 .env。新版使用 /mcp/v2，必须一起更新 Skill、两个 Go 程序和 Yak 插件，重启 Rhino 和 MCP 会话。默认开启局域网监听，旧配置中显式设置的 `"allowLan":false` 仍生效。跨设备配置参见 [连接说明](README.md#配置与插件启动)。不要在对话中粘贴 token。

1. 下载对应的 ZIP：
   - Codex 和犀牛在同一台电脑：Windows 下载 [windows.zip](dist/windows/rhino-mcp-modeling-windows-amd64.zip)，Apple Silicon Mac 下载 [mac-arm64.zip](dist/macos/rhino-mcp-modeling-macos-arm64.zip)。
   - 不同电脑：按运行 Codex 的电脑系统选择 ZIP；macOS 包仅支持 Apple Silicon。
2. 把下载的 ZIP 文件交给 Codex，输入：**安装 skill**。
3. 安装完成后，输入：**配置 犀牛 MCP**。
4. 按照提示输入信息，完成配置即可。

## English

Preserve models-logs and .env before upgrading. Update the Skill, both Go binaries and the Yak plugin together for /mcp/v2, then restart Rhino and the MCP session. LAN access is enabled by default. An existing explicit false is respected. To restrict access to localhost, set allowLan to false in config.json and restart Rhino. HTTP is unencrypted. Keep tokens out of chat.

1. Download the ZIP for your system:
   - Codex and Rhino on the same computer: download [windows.zip](dist/windows/rhino-mcp-modeling-windows-amd64.zip) for Windows or [mac-arm64.zip](dist/macos/rhino-mcp-modeling-macos-arm64.zip) for an Apple Silicon Mac.
   - Separate computers: choose the ZIP for the computer running Codex; the macOS package supports Apple Silicon only.
2. Give the downloaded ZIP file to Codex and enter: **Install the skill**.
3. Once installed, enter: **Configure Rhino MCP**.
4. Follow the prompts and provide the requested information to finish setup.
