package main

import (
	"context"
	"embed"
	"errors"
	"flag"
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

	"github.com/vasyakrg/kuberfix/internal/ai"
	"github.com/vasyakrg/kuberfix/internal/api"
	"github.com/vasyakrg/kuberfix/internal/cluster"
	"github.com/vasyakrg/kuberfix/internal/ui"
)

//go:embed all:web/dist
var webAssets embed.FS

// version is set at release time with -ldflags.
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "kuberfix:", err)
		os.Exit(1)
	}
}

func run() error {
	port := flag.Int("port", 0, "порт локального сервера (0 — свободный)")
	kubeconfig := flag.String("kubeconfig", "", "путь к kubeconfig (по умолчанию KUBECONFIG или ~/.kube/config)")
	noOpen := flag.Bool("no-open", false, "не открывать браузер")
	showVersion := flag.Bool("version", false, "показать версию")
	flag.Parse()

	if *showVersion {
		fmt.Printf("kuberfix %s\n", version)
		return nil
	}
	if *port < 0 || *port > 65535 {
		return fmt.Errorf("некорректный порт: %d", *port)
	}
	if flag.NArg() > 0 {
		return fmt.Errorf("лишние аргументы: %v", flag.Args())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	config, err := ai.ConfigFromInfisical(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ИИ-разбор недоступен: %v\n", err)
		config = ai.Config{Detail: err.Error()}
	}
	assistant, err := ai.New(config)
	if err != nil {
		return fmt.Errorf("настройка ИИ-провайдера: %w", err)
	}

	dist, err := fs.Sub(webAssets, "web/dist")
	if err != nil {
		return fmt.Errorf("встроенный интерфейс: %w", err)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return fmt.Errorf("запуск сервера: %w", err)
	}
	defer ln.Close()

	url := "http://" + ln.Addr().String() + "/"
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/api/", api.New(cluster.NewService(*kubeconfig), assistant))
	mux.Handle("/", ui.New(dist))
	srv := &http.Server{Handler: localOnly(mux), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	fmt.Printf("Kuberfix запущен: %s\n", url)
	if status := assistant.Status(); status.Configured {
		fmt.Printf("ИИ-разбор: %s / %s\n", status.Provider, status.Model)
	} else {
		fmt.Printf("ИИ-разбор не настроен: %s\n", status.Detail)
	}
	if !*noOpen {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(os.Stderr, "не удалось открыть браузер: %v\n", err)
		}
	}

	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func openBrowser(target string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "linux":
		cmd = exec.Command("xdg-open", target)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		return fmt.Errorf("неизвестная платформа %s", runtime.GOOS)
	}
	return cmd.Start()
}

// localOnly rejects requests whose Host is not loopback. It prevents DNS
// rebinding from exposing cluster data to a remote web page.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if parsed, _, err := net.SplitHostPort(host); err == nil {
			host = parsed
		}
		switch strings.ToLower(host) {
		case "127.0.0.1", "localhost", "::1":
			next.ServeHTTP(w, r)
		default:
			http.Error(w, "forbidden host", http.StatusForbidden)
		}
	})
}
