<div align="center">

<p align="center">
  <img src="assets/hamster-icon.png" width="128" alt="Hamster">
</p>

# Hamster

### 群晖 DSM 桌面客户端

使用 Go + Wails v3 构建的桌面应用，用原生 HTML、CSS 和 JavaScript 管理群晖 DSM。

[![Wails](https://img.shields.io/badge/Wails-v3-111111)](https://wails.io/)<br>
[![macOS](https://img.shields.io/badge/macOS-supported-000000?logo=apple&logoColor=white)](https://www.apple.com/macos/)
[![License](https://img.shields.io/badge/license-MIT-111111)](LICENSE)

[English](README.md) · 简体中文

<img src="assets/screenshot-overview.png" width="880" alt="Hamster 概览">

</div>

## Hamster 适合谁？

如果你希望在桌面上集中管理群晖 NAS，而不想单独启动前端开发服务器，Hamster 提供了一套轻量的 DSM 客户端：

- **一个桌面窗口**：Wails v3 把原生 Web 前端放进 macOS 桌面应用。
- **本机凭据保护**：登录 sid 只留在本机（macOS 登录钥匙串，Windows 上是权限为 0600 的私有文件）；可选择把 DSM 用户名和密码也保存在同一处。
- **一套管理功能**：概览、文件、用户、群组、共享权限和 Docker 都集中在侧边栏。
- **本地优先**：连接配置保存在本机，发布版前端资源直接嵌入 Go 程序。

## 功能

- DSM 登录、会话恢复和退出登录
- 系统概览：NAS 型号、运行时间、固件、主机名、温度、CPU、内存和存储
- 文件浏览：共享文件夹、目录导航、上传、下载、重命名、移动、删除和常见图片预览
- 左侧栏「照片」快捷入口：直达 `/home/Photos`
- 用户管理：用户列表、新建和删除
- 群组管理：查看成员并保存成员变更
- 共享权限：用户或群组的 RW / RO / NA 权限管理
- Docker：容器和镜像列表、启动、停止和删除
- 自签名证书信任开关
- 记住连接地址
- 可选记住登录凭据（macOS 钥匙串；Windows 上是本机私有文件）

## 快速开始

### 构建

需要 Go 1.27 或更新版本，以及 macOS 上可用的 WebKit 环境。

```bash
git clone https://github.com/15b883/hamster.git
cd hamster

go test ./...
go build -tags production -o dist/Hamster .
```

### 运行

```bash
./dist/Hamster
```

首次打开后，输入 DSM 的 Host、Port、用户名和密码。默认端口是 `5001`，默认启用 HTTPS。

也可以使用 Makefile：

```bash
make test
make build
make run
```

### 安装包

`make package` 会在 `dist/` 里打出三个未签名的安装包：

- `Hamster-<version>-macos-arm64.dmg`：Apple 芯片（M 系列）
- `Hamster-<version>-macos-amd64.dmg`：Intel Mac
- `Hamster-<version>-windows-amd64-setup.exe`：需要 `makensis`（macOS 上先执行 `brew install makensis`）

这些包没有 Apple 开发者签名，也没有公证。仍然可以装到 Mac 上：把应用拖进“应用程序”，然后右键点“打开”。如果系统提示已损坏，先去掉隔离标记再打开：

```bash
xattr -dr com.apple.quarantine /Applications/Hamster.app
```

Windows 的 SmartScreen 也会拦截未签名的安装程序，选“更多信息”，再选“仍要运行”。Windows 10 和 11 还需要 WebView2 运行库；当前的 Windows 11 一般已经自带。

## 项目结构

```text
hamster/
├── main.go                         # Wails 应用入口
├── internal/
│   ├── dsm/                        # DSM WebAPI、模型和文件传输
│   ├── services/                   # Wails 绑定服务和功能插件
│   ├── store/                      # 连接配置和钥匙串会话存储
│   └── gui/
│       └── assets/
│           ├── index.html          # 前端入口和侧边栏
│           ├── app.css             # 全局样式
│           ├── app.js              # 页面路由和公共工具
│           └── plugins/             # 按功能拆分的 JS / CSS
├── assets/
│   └── hamster-icon.png            # 项目图标
├── LICENSE
└── Makefile
```

前端不使用 React、Vue 或 Angular。`index.html` 直接定义页面结构，`app.js` 按导航动态加载 `plugins/<name>/` 下的模块。发布构建通过 Go 的 `//go:embed` 将 `internal/gui/assets` 打进应用，不需要单独运行前端服务器。

## DSM API

Hamster 通过群晖的单一入口访问 DSM WebAPI：

```text
{scheme}://{host}:{port}/webapi/entry.cgi
```

登录使用 `SYNO.API.Auth`。用户名和密码只通过 POST 表单发送；后续请求使用 `_sid`。文件、用户、群组、共享权限、Docker、存储和系统信息均由 `internal/dsm` 统一处理。

## 数据存储和隐私

- 登录时勾选「记住用户名和密码」，凭据只留在本机：macOS 登录钥匙串，或 Windows 用户配置目录下权限为 0600 的 `secrets.json`。取消勾选可在下次成功登录时清除，也可在「个人信息」中立即清除。
- 登录 sid 单独保存：服务名 `Hamster`，账户名 `DSMSession`。登出会清除 sid，但保留用户主动记住的凭据。
- 用户名和密码仍需发送给 DSM 完成登录验证。这里的「DSM」就是你自己配置的那台群晖 NAS（Host/Port 对应的设备），不是任何第三方服务器；Hamster 不会把凭据发送到其他任何地方。使用 HTTP 时网络传输未加密，请启用 HTTPS，尤其避免在不可信网络中登录。
- 连接配置写入 `~/Library/Application Support/Hamster/connection.json`，仅在开启「记住连接地址」时保存。
- 开启「信任自签名证书」意味着允许该连接接受未经系统验证的 HTTPS 证书，请只对可信的 NAS 使用。

## 许可证

Hamster 使用 MIT License 发布，详见 [LICENSE](LICENSE)。

项目图标：`assets/hamster-icon.png`。
