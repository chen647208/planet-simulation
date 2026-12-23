// Command planet-app 是桌面窗口壳：内嵌同仓的 planet-server（Go 单文件服务），
// 由它继续负责自解压 payload、127.0.0.1 服务与原生数据接口；本壳只负责拉起它、
// 读出它打印的访问地址，并让系统 WebView 窗口跳到该地址。
// 因此窗口版与浏览器版同源（协议+主机+端口），存档仓库互通。窗口关闭时收掉自己拉起的服务进程。
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// AppVersion 由发布流水线以 -ldflags "-X main.AppVersion=<版本>" 注入。
var AppVersion = "dev"

const serverURLTimeout = 60 * time.Second

type app struct {
	cmd     *exec.Cmd
	started atomic.Bool
	exited  atomic.Bool

	urlMu    sync.Mutex
	url      string
	errText  string
	urlReady chan struct{}
	urlOnce  sync.Once
}

func newApp() *app {
	return &app{urlReady: make(chan struct{})}
}

func (a *app) setReady(url, errText string) {
	a.urlMu.Lock()
	a.url = url
	a.errText = errText
	a.urlMu.Unlock()
	a.urlOnce.Do(func() { close(a.urlReady) })
}

func (a *app) ready() (string, string) {
	a.urlMu.Lock()
	defer a.urlMu.Unlock()
	return a.url, a.errText
}

// resolveServerBin 返回要拉起的 planet-server 路径：优先环境变量，便于开发调试；
// 否则释放内嵌文件到临时目录。内嵌文件缺失（未带 embedsidecar 标签构建）时给出明确报错。
func resolveServerBin() (string, error) {
	if p := os.Getenv("PLANET_SERVER_BIN"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("PLANET_SERVER_BIN 指向的文件不存在：%s", p)
		}
		return p, nil
	}
	if len(embeddedServer) == 0 {
		return "", fmt.Errorf("本构建没有内嵌 planet-server：开发时请设置环境变量 PLANET_SERVER_BIN，或按 desktop/README.md 带 embedsidecar 标签构建")
	}
	name := "planet-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir, err := os.MkdirTemp("", "planet-server-*")
	if err != nil {
		return "", err
	}
	bin := filepath.Join(dir, name)
	if err := os.WriteFile(bin, embeddedServer, 0o755); err != nil {
		return "", err
	}
	return bin, nil
}

func extractURL(line string) string {
	for _, f := range strings.Fields(line) {
		if strings.HasPrefix(f, "http://127.0.0.1:") {
			return strings.TrimRight(f, "\"'`)")
		}
	}
	return ""
}

func (a *app) launch() {
	bin, err := resolveServerBin()
	if err != nil {
		a.setReady("", err.Error())
		return
	}
	cmd := exec.Command(bin, "--no-browser")
	hideConsole(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		a.setReady("", err.Error())
		return
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		a.setReady("", fmt.Sprintf("启动 planet-server 失败：%v", err))
		return
	}
	a.cmd = cmd
	a.started.Store(true)
	fmt.Printf("planet-server 已启动：%s\n", bin)

	go func() {
		if err := cmd.Wait(); err != nil {
			fmt.Printf("planet-server 退出：%v\n", err)
		}
		a.exited.Store(true)
		if url, _ := a.ready(); url == "" {
			a.setReady("", "planet-server 在给出访问地址前已退出，请查看启动日志。")
		}
	}()

	buf := make([]byte, 4096)
	pending := ""
	for {
		n, err := stdout.Read(buf)
		if n > 0 {
			text := pending + string(buf[:n])
			lines := strings.Split(text, "\n")
			pending = lines[len(lines)-1]
			for _, line := range lines[:len(lines)-1] {
				fmt.Printf("[server] %s\n", line)
				if url := extractURL(line); url != "" {
					fmt.Printf("DESKTOP_SERVER_URL=%s\n", url)
					a.setReady(url, "")
				}
			}
		}
		if err != nil {
			break
		}
	}
}

// bootstrap 是 Wails 资产服务的唯一页面：等服务端地址就绪后跳过去。
// 跳转之后页面落在真实的 127.0.0.1 服务上（docs/packaging.md §7 转化条件 a）。
func (a *app) bootstrap() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		select {
		case <-a.urlReady:
		case <-time.After(serverURLTimeout):
		}
		url, errText := a.ready()
		if url == "" {
			if errText == "" {
				errText = "等待 planet-server 启动超时，请查看启动日志。"
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, "<html><body style='font-family:sans-serif;padding:24px'><h2>星球推演启动失败</h2><p>%s</p></body></html>", errText)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<html><head><meta http-equiv=\"refresh\" content=\"0;url=%s\">"+
			"<script>location.replace(%q)</script></head><body>正在打开星球推演…</body></html>", url, url)
	})
}

func (a *app) shutdown() {
	// 只收掉自己拉起且仍在运行的那个服务；复用已运行实例而退出的进程不在此列。
	if a.started.Load() && !a.exited.Load() && a.cmd != nil && a.cmd.Process != nil {
		_ = a.cmd.Process.Kill()
	}
}

func main() {
	a := newApp()
	go a.launch()

	title := "星球推演"
	if AppVersion != "" && AppVersion != "dev" {
		title = fmt.Sprintf("星球推演 %s", AppVersion)
	}
	err := wails.Run(&options.App{
		Title:  title,
		Width:  1280,
		Height: 820,
		AssetServer: &assetserver.Options{
			Handler: a.bootstrap(),
		},
		OnStartup: func(_ context.Context) {},
		OnShutdown: func(_ context.Context) {
			a.shutdown()
		},
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 1},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "desktop:", err)
		os.Exit(1)
	}
}
