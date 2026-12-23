# 桌面窗口版（planet-app）

跨平台单文件窗口壳：Windows、macOS、Linux，目标与 `planet-server` 一致（amd64/arm64 共 6 个）。

它不重做服务：启动时拉起内嵌的同版本 `planet-server`（自解压 payload、`127.0.0.1` 服务、原生数据接口全在那边），读出它打印的地址后让系统 WebView 窗口跳过去。窗口与浏览器版同源，存档按端口互通；关窗时收掉自己拉起的服务进程。本机已有实例在跑时，窗口直接连过去，不杀掉对方进程。

运行时依赖系统 WebView：Windows 需 WebView2 Evergreen（Win11 自带），macOS 用 WKWebView（系统自带），Linux 需 GTK3 与 WebKitGTK 4.1 运行时库（多数桌面发行版默认装有）。

## 开发构建（Linux 为例）

```bash
# 先建一份普通 planet-server（无 payload 标签），服务目录用已构建好的 site/
CGO_ENABLED=0 go build -o /tmp/opencode/planet-server ./server-go

cd desktop
go mod tidy
PLANET_SERVER_BIN=/tmp/opencode/planet-server PLANET_SITE=$PWD/../site \
  CGO_ENABLED=1 go build -tags "production webkit2_41" -o /tmp/opencode/planet-app .
PLANET_SERVER_BIN=/tmp/opencode/planet-server PLANET_SITE=$PWD/../site /tmp/opencode/planet-app
```

标签口径：Linux 带 `webkit2_41`；macOS、Windows 只带 `production`。Windows 发布还要加 `-ldflags "-H windowsgui"`，避免闪控制台窗口。

## 发布构建（流水线做法，见 .github/workflows/release.yml 的 desktop-window job）

每个目标在本系统机器上，先以 payload 标签构建单文件 `planet-server`，拷进 `desktop/sidecar/planet-server.bin`，再带 `embedsidecar` 标签构建本壳：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags payload -trimpath \
  -ldflags "-s -w -X main.AppVersion=<版本> -X main.Build=<构建号>" \
  -o desktop/sidecar/planet-server.bin ./server-go
cd desktop && CGO_ENABLED=1 go build -tags "production embedsidecar" \
  -ldflags "-s -w -H windowsgui -X main.AppVersion=<版本>" \
  -o planet-app-<版本>-windows-amd64.exe .
```

说明：`sidecar/planet-server.bin` 不入库（见 `.gitignore`）；正式发布文件名 `planet-app-<version>-<os>-<arch>[.exe]`，与 `docs/packaging.md` 的桌面单文件命名并列。Windows/macOS/Linux × amd64/arm64 六个目标各产物一份。
