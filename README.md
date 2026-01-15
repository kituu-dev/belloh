# Yeet 🚀

A lightweight, fast development server with hot reload for static websites. Built with Go.

## Features

✨ **Hot Reload** - Automatically refreshes your browser when files change  
📁 **Static File Serving** - Serves HTML, CSS, JavaScript, images, and more  
🎨 **Pretty CLI** - Beautiful console output with emojis and timestamps  
⚡ **Fast** - Built with Go for maximum performance  
🔍 **Smart Watching** - Ignores `node_modules` and hidden files  
🌐 **Auto Browser Open** - Optionally opens your browser automatically

## Installation

### Prerequisites

- Go 1.16 or higher installed on your system

### Install from source

```bash
# Clone or download the repository
git clone https://github.com/whistlink/yeet.git
cd yeet

# Initialize Go module
go mod init github.com/whistlink/yeet
go mod tidy

# Install globally
go install
```

### Add to PATH

**Linux/Mac** - Add to `~/.bashrc` or `~/.zshrc`:

```bash
export PATH=$PATH:$(go env GOPATH)/bin
```

**Windows PowerShell** - Add to your PowerShell profile:

```powershell
notepad $PROFILE
# Add this line:
$env:PATH += ";$env:USERPROFILE\go\bin"
```

### Verify installation

```bash
yeet -h
```

## Usage

### Basic Commands

```bash
# Serve current directory on port 3000
yeet

# Serve a specific directory
yeet -dir ./dist

# Use a different port
yeet -port 8080

# Don't open browser automatically
yeet -open=false

# Combine multiple flags
yeet -dir ./public -port 5000 -open=false
```

### Command Line Flags

| Flag    | Default | Description                           |
| ------- | ------- | ------------------------------------- |
| `-dir`  | `.`     | Directory to serve                    |
| `-port` | `3000`  | Port to listen on                     |
| `-open` | `true`  | Automatically open browser on startup |
| `-file` | `""`    | Individual HTML file to serve         |

### Examples

**Serve a React build folder:**

```bash
cd my-react-app
npm run build
yeet -dir ./build
```

**Run on a different port:**

```bash
yeet -port 8080
```

**Serve without opening browser:**

```bash
yeet -open=false
```

**Serve a specific project:**

```bash
yeet -dir ~/projects/my-website -port 3000
```

## How It Works

1. **File Watching** - Monitors your directory for file changes
2. **SSE Connection** - Establishes a Server-Sent Events connection with the browser
3. **Script Injection** - Automatically injects reload script into HTML files
4. **Hot Reload** - Triggers browser refresh when files change (debounced 150ms)

## Output Example

```
┌────────────────────────────────────────┐
│ 🚀 LiveGo Server Running               │
├────────────────────────────────────────┤
│ 📁 Directory: /home/user/myproject     │
│ 🌐 Local:     http://localhost:3000    │
│ 🔄 Hot Reload: enabled                 │
└────────────────────────────────────────┘

👀 Watching for file changes...

[15:04:23] 🌐 /index.html
[15:04:23] 🎨 /style.css
[15:04:23] ⚡ /script.js
[15:04:30] 🔄 Hot reload triggered (1 client)
```

## File Type Icons

The server uses emoji icons to identify different file types in the console:

- 🌐 HTML files
- 🎨 CSS files
- ⚡ JavaScript files
- 🖼️ Images (PNG, JPG, SVG)
- 📄 Other files

## Ignored Files

LiveGo automatically ignores:

- `node_modules` directory
- Hidden files and directories (starting with `.`)
- System files

## Troubleshooting

### Port already in use

```bash
# Use a different port
yeet -port 8080
```

### Command not found

Make sure Go's bin directory is in your PATH:

```bash
# Check if it's installed
which yeet  # Linux/Mac
Get-Command yeet  # Windows PowerShell

# Verify Go bin is in PATH
echo $PATH | grep go/bin  # Linux/Mac
$env:PATH -split ';' | Select-String "go\\bin"  # Windows
```

### Hot reload not working

- Check browser console for connection errors
- Make sure you're editing files in the served directory
- Verify the reload script is injected (view page source, look for `/__yeet_reload.js`)

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

MIT License - feel free to use this in your projects!

## Credits

Built with:

- [fsnotify](https://github.com/fsnotify/fsnotify) - Cross-platform file system notifications
- Go standard library

---

**Made with ❤️ for developers who love fast iteration**

```

Save this as `README.md` in your project root! 📝
```
