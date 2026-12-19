package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func detectIP() string {
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.IsLoopback() {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil && !v4.IsLinkLocalUnicast() {
				return v4.String()
			}
		}
	}
	return "127.0.0.1"
}

func listenPort(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return "2095"
	}
	return port
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(c int) {
	s.code = c
	s.ResponseWriter.WriteHeader(c)
}

func logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/sub/") || sw.code >= 400 {
			log.Printf("%s %s -> %d (%s) %s", r.Method, r.URL.Path, sw.code, time.Since(start).Round(time.Millisecond), clientIP(r))
		}
	})
}

func spaHandler(sub fs.FS, fileServer http.Handler) http.HandlerFunc {
	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.Error(w, "index missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/sub/") {
			http.NotFound(w, r)
			return
		}
		if p == "" || p == "." {
			serveIndex(w, r)
			return
		}
		if f, err := sub.Open(p); err == nil {
			st, serr := f.Stat()
			_ = f.Close()
			if serr == nil && !st.IsDir() {
				if strings.HasSuffix(p, ".html") {
					serveIndex(w, r)
					return
				}
				w.Header().Set("Cache-Control", "no-cache")
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		serveIndex(w, r)
	}
}

func main() {
	listen := flag.String("listen", envOr("PANEL_LISTEN", ":2095"), "listen address (e.g. :2095 or [::]:2095)")
	dataDir := flag.String("data", envOr("PANEL_DATA_DIR", "./data"), "data directory")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("speedvpn-panel", panelVersion)
		return
	}

	store, err := OpenStore(*dataDir)
	if err != nil {
		log.Fatalf("cannot open data directory %q: %v", *dataDir, err)
	}

	var setupDone bool
	var token string
	store.Read(func(st *State) {
		setupDone = st.SetupDone
		token = st.SetupToken
	})
	if !setupDone && token != "" {
		tokenPath := filepath.Join(*dataDir, "setup_token.txt")
		_ = os.WriteFile(tokenPath, []byte(token+"\n"), 0o600)
		ip := detectIP()
		port := listenPort(*listen)
		fmt.Println("============================================================")
		fmt.Println(" SpeedVPN panel is ready for first-time setup")
		fmt.Printf(" Setup link:  http://%s:%s/setup?token=%s\n", ip, port, token)
		fmt.Printf(" Local link:  http://127.0.0.1:%s/setup?token=%s\n", port, token)
		fmt.Printf(" Token file:  %s\n", tokenPath)
		fmt.Println("============================================================")
	}

	app := newAPI(store)
	mux := app.routes()
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embedded web files missing: %v", err)
	}
	mux.Handle("/", spaHandler(sub, http.FileServerFS(sub)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go app.licenseLoop(ctx)

	srv := &http.Server{
		Addr:              *listen,
		Handler:           logMW(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("SpeedVPN panel %s listening on %s (data: %s)", panelVersion, *listen, *dataDir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}
