package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/fsnotify/fsnotify"
)

var (
	clients   = make(map[chan struct{}]bool)
	clientsMu sync.Mutex

	reloadMu      sync.Mutex
	reloadPending bool
)

const version = "1.0.0"

// Terminal color codes
const (
	bold    = "1"
	gray    = "90"
	red     = "31"
	green   = "32"
	yellow  = "33"
	magenta = "35"
	cyan    = "36"
)

const banner = `
 _          _ _       _
| |__   ___| | | ___ | |__
| '_ \ / _ \ | |/ _ \| '_ \
| |_) |  __/ | | (_) | | | |
|_.__/ \___|_|_|\___/|_| |_|
`

var useColor = supportsColor()

// supportsColor is false when output is redirected or NO_COLOR is set
func supportsColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := os.Stdout.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		// Older Windows consoles print the codes as text, so only color known terminals
		return os.Getenv("WT_SESSION") != "" || os.Getenv("TERM_PROGRAM") != ""
	}
	return os.Getenv("TERM") != "dumb"
}

func paint(color, text string) string {
	if !useColor {
		return text
	}
	return "\033[" + color + "m" + text + "\033[0m"
}

func main() {
	dir := flag.String("dir", ".", "directory to serve")
	port := flag.Int("port", 5173, "port to listen on")
	open := flag.Bool("open", true, "open browser automatically")
	file := flag.String("file", "", "individual html file to serve (can be absolute or relative path)")
	host := flag.String("host", "127.0.0.1", "address to listen on (0.0.0.0 allows other devices on your network)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("belloh", version)
		return
	}

	var root string
	var fileMode bool
	var targetFile string

	if *file != "" {
		// File mode - serve a specific file
		fileMode = true
		absFile, err := filepath.Abs(*file)
		if err != nil {
			fmt.Println(paint(red, fmt.Sprintf("Error: could not resolve file path: %v", err)))
			os.Exit(1)
		}

		// Check if file exists
		if _, err := os.Stat(absFile); os.IsNotExist(err) {
			fmt.Println(paint(red, fmt.Sprintf("Error: file not found: %s", absFile)))
			os.Exit(1)
		}

		targetFile = absFile
		root = filepath.Dir(absFile) // Watch the directory containing the file
	} else {
		// Directory mode - serve entire directory
		var err error
		root, err = filepath.Abs(*dir)
		if err != nil {
			fmt.Println(paint(red, fmt.Sprintf("Error: %v", err)))
			os.Exit(1)
		}
	}

	// Follow links once, so later checks compare real locations
	if realRoot, err := filepath.EvalSymlinks(root); err == nil {
		root = realRoot
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		fmt.Println(paint(red, fmt.Sprintf("Error: folder not found: %s", root)))
		os.Exit(1)
	}

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	browseHost := *host
	if ip := net.ParseIP(*host); *host == "" || (ip != nil && ip.IsUnspecified()) {
		browseHost = "127.0.0.1"
	}
	address := "http://" + net.JoinHostPort(browseHost, strconv.Itoa(*port))

	// Claim the port before printing anything, so a busy port is reported clearly
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Println(paint(red, fmt.Sprintf("Error: could not use port %d: %v", *port, err)))
		fmt.Println(paint(yellow, "Another server may still be running. Stop it, or choose a port with -port."))
		os.Exit(1)
	}

	fmt.Println(paint(cyan, banner))
	if fileMode {
		fmt.Printf("  %s  %s\n", paint(gray, "File:     "), targetFile)
	} else {
		fmt.Printf("  %s  %s\n", paint(gray, "Directory:"), root)
	}
	fmt.Printf("  %s  %s\n", paint(gray, "Address:  "), paint(bold, address))
	fmt.Printf("  %s  %s\n\n", paint(gray, "Reload:   "), paint(green, "enabled"))
	if !isLoopback(*host) {
		fmt.Println(paint(yellow, "Warning: other devices on your network can open the files in this folder."))
		fmt.Println()
	}
	fmt.Printf("%s\n\n", paint(gray, "Watching for file changes. Press Ctrl+C to stop."))

	go watch(root)

	if *open {
		go openBrowser(address)
	}

	server := &http.Server{
		Handler:           newHandler(root, targetFile, *host),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := server.Serve(listener); err != nil {
		fmt.Println(paint(red, fmt.Sprintf("Error: server failed to start: %v", err)))
		os.Exit(1)
	}
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// newHandler serves the files in root. If targetFile is set, it is shown at "/".
func newHandler(root, targetFile, host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__belloh_events", sseHandler)
	mux.HandleFunc("/__belloh_reload.js", reloadScript)
	mux.Handle("/", fileHandler(root, targetFile))
	return noCache(checkHost(host, mux))
}

// noCache stops the browser from reusing files saved from another project
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Ignore cached copies the browser already has
		r.Header.Del("If-Modified-Since")
		next.ServeHTTP(w, r)
	})
}

// checkHost rejects requests made under an unknown domain name. Without this,
// a website could point its own domain at your computer and read your files.
func checkHost(allowed string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			name = h
		}
		name = strings.TrimSuffix(strings.TrimPrefix(name, "["), "]")
		if !strings.EqualFold(name, "localhost") && net.ParseIP(name) == nil && !strings.EqualFold(name, allowed) {
			http.Error(w, "Forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isHidden reports whether any part of a slash separated path starts with a dot
func isHidden(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part != "." && strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

// resolve turns a URL path into a real file inside root. It refuses hidden
// files, and links that lead to hidden files or outside root.
func resolve(root, urlPath string) (string, bool) {
	clean := path.Clean("/" + urlPath)
	if isHidden(clean) || strings.Contains(clean, `\`) {
		return "", false
	}
	if runtime.GOOS == "windows" && strings.Contains(clean, ":") {
		return "", false
	}
	real, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(clean)))
	if err != nil {
		return "", false
	}
	// A path outside root starts with "..", which counts as hidden
	rel, err := filepath.Rel(root, real)
	if err != nil || isHidden(filepath.ToSlash(rel)) {
		return "", false
	}
	return real, true
}

// visibleFS leaves hidden files out of folder listings
type visibleFS struct{ http.FileSystem }

func (v visibleFS) Open(name string) (http.File, error) {
	if isHidden(name) {
		return nil, os.ErrNotExist
	}
	f, err := v.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	return visibleFile{f}, nil
}

type visibleFile struct{ http.File }

func (v visibleFile) Readdir(n int) ([]os.FileInfo, error) {
	entries, err := v.File.Readdir(n)
	visible := entries[:0]
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			visible = append(visible, entry)
		}
	}
	return visible, err
}

var (
	bodyEnd = regexp.MustCompile(`(?i)</body>`)
	htmlEnd = regexp.MustCompile(`(?i)</html>`)
)

// inject adds the reload script before </body> or </html>, or at the end
func inject(html string) string {
	for _, tag := range []*regexp.Regexp{bodyEnd, htmlEnd} {
		if found := tag.FindAllStringIndex(html, -1); found != nil {
			i := found[len(found)-1][0]
			return html[:i] + reloadInject() + html[i:]
		}
	}
	return html + reloadInject()
}

func isHTML(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".html" || ext == ".htm"
}

func serveHTML(w http.ResponseWriter, r *http.Request, file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		http.Error(w, "Error reading file", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, inject(string(data)))
	logRequest(r, "text/html")
}

func fileHandler(root, targetFile string) http.HandlerFunc {
	listing := http.FileServer(visibleFS{http.Dir(root)})

	return func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		if clean == "/" && targetFile != "" {
			serveHTML(w, r, targetFile)
			return
		}

		real, ok := resolve(root, clean)
		if !ok {
			http.NotFound(w, r)
			return
		}
		info, err := os.Stat(real)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		if info.IsDir() {
			// Folders need a trailing slash, or relative links break
			if !strings.HasSuffix(r.URL.Path, "/") {
				target := url.URL{Path: "./" + path.Base(clean) + "/"}
				http.Redirect(w, r, target.String(), http.StatusFound)
				return
			}
			if index, ok := resolve(root, path.Join(clean, "index.html")); ok {
				serveHTML(w, r, index)
				return
			}
			logRequest(r, "")
			listing.ServeHTTP(w, r)
			return
		}

		if isHTML(clean) {
			serveHTML(w, r, real)
			return
		}

		f, err := os.Open(real)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		logRequest(r, "")
		http.ServeContent(w, r, path.Base(clean), info.ModTime(), f)
	}
}

func logRequest(r *http.Request, contentType string) {
	timestamp := time.Now().Format("15:04:05")
	// Strip control characters so a request cannot alter the terminal
	name := strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, r.URL.Path)
	if name == "/" {
		name = "/index.html"
	}

	label, color := "FILE", gray
	if contentType == "text/html" {
		label, color = "HTML", cyan
	} else if strings.HasSuffix(name, ".css") {
		label, color = "CSS", magenta
	} else if strings.HasSuffix(name, ".js") {
		label, color = "JS", yellow
	} else if strings.Contains(name, "image") || strings.HasSuffix(name, ".png") || strings.HasSuffix(name, ".jpg") || strings.HasSuffix(name, ".svg") {
		label, color = "IMAGE", green
	}

	fmt.Printf("%s : %s %s\n", paint(gray, "["+timestamp+"]"), paint(color, fmt.Sprintf("%-6s", label)), name)
}

func reloadInject() string {
	return `
<script src="/__belloh_reload.js"></script>
`
}

func reloadScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	w.Write([]byte(`
	console.log('belloh reload connected!');
	const es = new EventSource("/__belloh_events");
	es.onmessage = () => {
	console.log('Reloading...');
	location.reload();
	};
	es.onerror = () => console.log('belloh reload connection lost');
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
		message := fmt.Sprintf("Files changed, reloading %d browser tab%s", count, plural(count))
		fmt.Printf("%s : %s\n", paint(gray, "["+timestamp+"]"), paint(green, message))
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

// addFolders watches root and its subfolders, skipping hidden ones and node_modules
func addFolders(watcher *fsnotify.Watcher, root string) {
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if p != root && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		watcher.Add(p)
		return nil
	})
}

func watch(root string) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Println(paint(red, fmt.Sprintf("Error: could not watch files: %v", err)))
		return
	}
	defer watcher.Close()

	addFolders(watcher, root)

	for {
		select {
		case e := <-watcher.Events:
			if e.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
				// Ignore hidden files and system files
				if !strings.HasPrefix(filepath.Base(e.Name), ".") {
					// If a new directory was created, watch it
					if e.Op&fsnotify.Create != 0 {
						if info, err := os.Stat(e.Name); err == nil && info.IsDir() {
							if info.Name() != "node_modules" {
								addFolders(watcher, e.Name)
							}
						}
					}
					triggerReload()
				}
			}
		case err := <-watcher.Errors:
			fmt.Println(paint(red, fmt.Sprintf("Watch error: %v", err)))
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
		fmt.Printf("%s\n\n", paint(gray, "Opening browser..."))
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
