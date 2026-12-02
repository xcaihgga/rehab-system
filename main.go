package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed index.html manifest.json sw.js icon-192.png icon-512.png
var staticFS embed.FS

const (
	appName    = "康复病历工作台"
	basePort   = 18567
	maxRetries = 5
)

func main() {
	fmt.Printf("%s - 绿色离线版\n", appName)
	fmt.Println("数据使用浏览器 localStorage 本地存储，关闭后不联网可用。")
	fmt.Println("----------------------------------------")

	addr, err := findListenAddr("127.0.0.1", basePort, maxRetries)
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法绑定端口：%v\n", err)
		os.Exit(1)
	}

	sub, _ := fs.Sub(staticFS, ".")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动监听失败：%v\n", err)
		os.Exit(1)
	}

	url := "http://" + addr + "/"
	fmt.Printf("已启动：%s\n", url)
	fmt.Println("关闭此窗口即退出。")

	// 等 server 就绪再开浏览器
	go func() {
		time.Sleep(400 * time.Millisecond)
		if err := openBrowser(url); err != nil {
			fmt.Printf("（自动开浏览器失败，请手动访问：%s）\n", url)
		}
	}()

	// Ctrl+C 优雅退出
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		fmt.Println("\n正在退出...")
		srv.Close()
	}()

	if err := srv.Serve(ln); err != nil && !isClosedConn(err) {
		fmt.Fprintf(os.Stderr, "服务异常：%v\n", err)
	}
	fmt.Println("已关闭。再见。")
}

func isClosedConn(err error) bool {
	return strings.Contains(err.Error(), "use of closed network connection")
}

func findListenAddr(host string, port, retries int) (string, error) {
	for i := 0; i < retries; i++ {
		addr := net.JoinHostPort(host, strconv.Itoa(port+i))
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			ln.Close()
			return addr, nil
		}
	}
	return "", fmt.Errorf("端口 %d 到 %d 都被占用", port, port+retries-1)
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		for _, name := range []string{"xdg-open", "wslview", "sensible-browser"} {
			if _, err := exec.LookPath(name); err == nil {
				cmd = exec.Command(name, url)
				break
			}
		}
		if cmd == nil {
			return fmt.Errorf("找不到可用的浏览器启动器")
		}
	}
	return cmd.Start()
}
