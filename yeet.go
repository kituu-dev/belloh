package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

var (
	clients   = make(map[chan struct{}]bool)
	clientsMu sync.Mutex

	reloadMu      sync.Mutex
	reloadPending bool
)

func main() {
	dir := flag.String("dir", ".", "directory to serve")
	port := flag.Int("port", 5173, "port to listen on")
	open := flag.Bool("open", true, "open browser automatically")
	flag.Parse()

	root, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Printf("❌ Error: %v\n", err)
		os.Exit(1)
	}

	go watch(root)

	http.HandleFunc("/__yeet_events", sseHandler)
	http.HandleFunc("/__yeet_reload.js", reloadScript)
	http.Handle("/", fileHandler(root))

	addr := fmt.Sprintf(":%d", *port)
	url := fmt.Sprintf("http://localhost%s", addr)

	fmt.Println("┌────────────────────────────────────────┐")
	fmt.Printf(" │🚀 Yeet Server Running               	 │\n")
	fmt.Println("├────────────────────────────────────────┤")
	fmt.Printf("│ 📁 Directory: %-24s │\n", truncate(root, 24))
	fmt.Printf("│ 🌐 Local:     %-24s │\n", url)
	fmt.Printf("│ 🔄 Hot Reload: enabled                 │\n")
	fmt.Println("└────────────────────────────────────────┘")
	fmt.Println()
	fmt.Printf("👀 Watching for file changes...\n\n")

	if *open {
		go openBrowser(url)
	}

	if err := http.ListenAndServe(addr, nil); err != nil {
		fmt.Printf("❌ Server error: %v\n", err)
		os.Exit(1)
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "..." + s[len(s)-max+3:]
}

func fileHandler(root string) http.HandlerFunc {
	fileServer := http.FileServer(http.Dir(root))

	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// Build the file system path
		fsPath := filepath.Join(root, filepath.Clean(path))

		// Check if it's a file that exists
		info, err := os.Stat(fsPath)

		// If it's a directory, check for index.html
		if err == nil && info.IsDir() {
			indexPath := filepath.Join(fsPath, "index.html")
			if _, err := os.Stat(indexPath); err == nil {
				fsPath = indexPath
				path = filepath.Join(path, "index.html")
			}
		}

		// If the file exists and is an HTML file, inject reload script
		if err == nil && strings.HasSuffix(fsPath, ".html") {
			f, err := os.Open(fsPath)
			if err != nil {
				fileServer.ServeHTTP(w, r)
				return
			}
			defer f.Close()

			data, err := io.ReadAll(f)
			if err != nil {
				fileServer.ServeHTTP(w, r)
				return
			}

			html := string(data)

			// Inject before closing </body> or </html> tag, or at the end
			if idx := strings.LastIndex(strings.ToLower(html), "</body>"); idx != -1 {
				html = html[:idx] + reloadInject() + html[idx:]
			} else if idx := strings.LastIndex(strings.ToLower(html), "</html>"); idx != -1 {
				html = html[:idx] + reloadInject() + html[idx:]
			} else {
				html += reloadInject()
			}

			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(html))

			logRequest(r, "text/html")
			return
		}

		// For everything else, use the file server
		logRequest(r, "")
		fileServer.ServeHTTP(w, r)
	}
}

func logRequest(r *http.Request, contentType string) {
	timestamp := time.Now().Format("15:04:05")
	path := r.URL.Path
	if path == "/" {
		path = "/index.html"
	}

	emoji := "📄"
	if contentType == "text/html" {
		emoji = "🌐"
	} else if strings.HasSuffix(path, ".css") {
		emoji = "🎨"
	} else if strings.HasSuffix(path, ".js") {
		emoji = "⚡"
	} else if strings.Contains(path, "image") || strings.HasSuffix(path, ".png") || strings.HasSuffix(path, ".jpg") || strings.HasSuffix(path, ".svg") {
		emoji = "🖼️"
	}

	fmt.Printf("[%s] %s %s\n", timestamp, emoji, path)
}

func reloadInject() string {
	return `
<script src="/__yeet_reload.js"></script>
`
}

func reloadScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	w.Write([]byte(`
console.log('🔄 LiveGo hot reload connected');
const es = new EventSource("/__yeet_events");
es.onmessage = () => {
	console.log('🔄 Reloading...');
	location.reload();
};
es.onerror = () => console.log('⚠️ LiveGo connection lost');
`))
}

func sseHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch := make(chan struct{}, 1)
	register(ch)
	defer unregister(ch)

	// keep connection alive
	w.Write([]byte(": connected\n\n"))
	flusher.Flush()

	ctx := r.Context()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
			w.Write([]byte("data: reload\n\n"))
			flusher.Flush()
		}
	}
}

func register(ch chan struct{}) {
	clientsMu.Lock()
	clients[ch] = true
	clientsMu.Unlock()
}

func unregister(ch chan struct{}) {
	clientsMu.Lock()
	delete(clients, ch)
	close(ch)
	clientsMu.Unlock()
}

func broadcast() {
	clientsMu.Lock()
	count := len(clients)
	for ch := range clients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	clientsMu.Unlock()

	if count > 0 {
		timestamp := time.Now().Format("15:04:05")
		fmt.Printf("[%s] 🔄 Hot reload triggered (%d client%s)\n", timestamp, count, plural(count))
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func triggerReload() {
	reloadMu.Lock()
	if reloadPending {
		reloadMu.Unlock()
		return
	}
	reloadPending = true
	reloadMu.Unlock()

	go func() {
		time.Sleep(150 * time.Millisecond)
		broadcast()
		reloadMu.Lock()
		reloadPending = false
		reloadMu.Unlock()
	}()
}

func watch(root string) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Printf("❌ Watch error: %v\n", err)
		return
	}
	defer watcher.Close()

	// Add all directories
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if d != nil && d.IsDir() && !strings.Contains(path, "node_modules") && !strings.HasPrefix(filepath.Base(path), ".") {
			watcher.Add(path)
		}
		return nil
	})

	for {
		select {
		case e := <-watcher.Events:
			if e.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
				// Ignore hidden files and system files
				if !strings.HasPrefix(filepath.Base(e.Name), ".") {
					// If a new directory was created, watch it
					if e.Op&fsnotify.Create != 0 {
						if info, err := os.Stat(e.Name); err == nil && info.IsDir() {
							watcher.Add(e.Name)
						}
					}
					triggerReload()
				}
			}
		case err := <-watcher.Errors:
			fmt.Printf("⚠️ Watch error: %v\n", err)
		}
	}
}

func openBrowser(url string) {
	time.Sleep(500 * time.Millisecond) // Give server time to start

	var cmd *exec.Cmd
	switch {
	case fileExists("/usr/bin/xdg-open"):
		cmd = exec.Command("xdg-open", url)
	case fileExists("/usr/bin/open"):
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("cmd", "/c", "start", url)
	}

	if err := cmd.Start(); err == nil {
		fmt.Printf("🌐 Opening browser...\n\n")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
