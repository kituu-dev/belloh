# Belloh

A lightweight, fast development server with hot reload for static websites. Built with Go.

## Features

- **Hot Reload** - Automatically refreshes your browser when files change
- **Static File Serving** - Serves HTML, CSS, JavaScript, images, and more
- **Clean CLI** - Readable console output with timestamps
- **Fast** - Built with Go for maximum performance
- **Smart Watching** - Ignores `node_modules` and hidden files
- **Auto Browser Open** - Optionally opens your browser automatically

## Installation

### Download

Unzip the file for your system and put `belloh` (`belloh.exe` on Windows) in a folder on your PATH.

### Build from source

Requires Go 1.23 or higher.

```bash
git clone https://github.com/kituu-dev/belloh.git
cd belloh
go mod tidy
go test ./...
go install
```

`go install` places the program in `$(go env GOPATH)/bin`. Add that folder to your PATH if `belloh` is not found.

## Usage

### Basic Commands

```bash
# Serve current directory on port 5173
belloh

# Serve a specific directory
belloh -dir ./dist

# Use a different port
belloh -port 8080

# Don't open browser automatically
belloh -open=false

# Combine multiple flags
belloh -dir ./public -port 5000 -open=false
```

### Command Line Flags

| Flag    | Default | Description                           |
| ------- | ------- | ------------------------------------- |
| `-dir`  | `.`     | Directory to serve                    |
| `-port` | `5173`  | Port to listen on                     |
| `-open` | `true`  | Automatically open browser on startup |
| `-file` | `""`    | Individual HTML file to serve         |
| `-host` | `127.0.0.1` | Address to listen on              |
| `-version` | `false` | Print the version and exit         |

### Examples

**Serve a React build folder:**

```bash
cd my-react-app
npm run build
belloh -dir ./build
```

**Run on a different port:**

```bash
belloh -port 8080
```

**Serve without opening browser:**

```bash
belloh -open=false
```

**Serve a specific project:**

```bash
belloh -dir ~/projects/my-website -port 3000
```

## Security

Belloh is a local development tool. Do not use it to host a live website.

- Only your own computer can connect by default. To test on a phone on a trusted network, run `belloh -host 0.0.0.0`, then open your computer's IP address on the phone.
- Files and folders whose names start with `.` are never served.
- Links that lead outside the served folder are not followed.
- Requests made under unknown domain names are refused.

## How It Works

1. **File Watching** - Monitors your directory for file changes
2. **SSE Connection** - Establishes a Server-Sent Events connection with the browser
3. **Script Injection** - Automatically injects reload script into HTML files
4. **Hot Reload** - Triggers browser refresh when files change (debounced 150ms)

## Output Example

```
 _          _ _       _
| |__   ___| | | ___ | |__
| '_ \ / _ \ | |/ _ \| '_ \
| |_) |  __/ | | (_) | | | |
|_.__/ \___|_|_|\___/|_| |_|

  Directory:  /home/user/myproject
  Address:    http://127.0.0.1:5173
  Reload:     enabled

Watching for file changes. Press Ctrl+C to stop.

[15:04:23] : HTML   /index.html
[15:04:23] : CSS    /style.css
[15:04:23] : JS     /script.js
[15:04:30] : Files changed, reloading 1 browser tab
```

The console output is colored in supported terminals. Set the `NO_COLOR` environment variable to turn colors off.

## Request Labels

Each request in the console is labelled by file type: `HTML`, `CSS`, `JS`, `IMAGE` (PNG, JPG, SVG) or `FILE` (anything else).

## Ignored Files

Belloh automatically ignores:

- `node_modules` directory
- Hidden files and directories (starting with `.`)
- System files

## Troubleshooting

### Port already in use

```bash
# Use a different port
belloh -port 8080
```

### Command not found

Make sure Go's bin directory is in your PATH:

```bash
# Check if it's installed
which belloh  # Linux/Mac
Get-Command belloh  # Windows PowerShell

# Verify Go bin is in PATH
echo $PATH | grep go/bin  # Linux/Mac
$env:PATH -split ';' | Select-String "go\\bin"  # Windows
```

### Hot reload not working

- Check browser console for connection errors
- Make sure you're editing files in the served directory
- Verify the reload script is injected (view page source, look for `/__belloh_reload.js`)

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

MIT. See [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Credits

Built with:

- [fsnotify](https://github.com/fsnotify/fsnotify) - Cross-platform file system notifications
- Go standard library

---

**Made for developers who love fast iteration**
