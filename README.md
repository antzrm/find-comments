# 🔍 Find-Comments

**Find-Comments** is a fast, noise-filtered crawler that extracts comments (`// ...`, `/* ... */`, etc.) from HTML, JavaScript, and CSS responses.

It is designed to uncover hidden secrets, TODOs, developer notes, and old endpoint references that generic source code scanners often miss. Suited for  for **Bug Bounty Recon** and **lab / test environments**.

## 🚀 Features
- **Smart Parsing:** Handles HTML, JS, and CSS files correctly using tokenization (not just Regex).
- **Headless Chrome:** Option to render DOM-heavy apps (React/Vue/Angular) to find comments generated dynamically.
- **Noise Reduction:**
    - Auto-detects "Soft 404s" (SPAs redirecting to index).
    - Filters out binary files, minified code noise, and map files.
    - `-no-css` flag to skip style-related comments.
- **Pipeline Ready:** Reads URLs from STDIN for easy integration with `ffuf`, `feroxbuster`, or `katana`.
- **Deduplication:** `-unique` flag suppresses duplicate comments seen across multiple pages.
    
## 📦 Installation
You can install the tool by downloading a pre-compiled binary or building it from source.
### Option 1: Download Binary (Recommended)
1. Go to the [Releases Page](https://github.com/YOUR_USERNAME/find-comments/releases).
2. Download the archive for your operating system (Linux, macOS, or Windows).
3. Extract the binary and move it to your system path:
    **Linux / macOS:**
    ```bash
    tar -xvf find-comments-linux-amd64.tar.gz
    chmod +x find-comments
    sudo mv find-comments /usr/local/bin/
    ```
    **Windows:**
    - Extract the ZIP file.
    - Move `find-comments.exe` to a folder in your PATH (or run it directly from the current folder).
### Option 2: Build from Source
If you have Go installed (1.19+), you can build the tool yourself.
**Method A: Quick Install**
```go
go install github.com/antzrm/find-comments@latest
```
**Method B: Manual Build**
```bash
git clone https://github.com/antzrm/find-comments.git
cd find-comments
go mod tidy
go build -ldflags "-s -w" -o find-comments .
upx find-comments
sudo mv find-comments /usr/local/bin/
```

## 🛠️ Usage
### Basic Scan
Scan a single URL:
```bash
find-comments -u https://target.com
```
### The "Clean" Scan (Recommended)
Scan a list of URLs, ignore CSS noise, and hide duplicates:
```bash
cat urls.txt | find-comments -unique -no-css
```
### ⚡ Active Recon Pipeline (Fuzzing)
Combine with `feroxbuster` or `ffuf` to find comments in hidden directories or backup files.

**Using Katana:**                                                                                                                                                        
```bash
katana -u https://target.com -d 3 -silent | find-comments -unique -no-css -o target.html
```
**Using Feroxbuster:**
```bash
# Find hidden directories and immediately scan them for comments
feroxbuster -u https://target.com --silent --json \
  | jq -r '.url' \
  | find-comments -unique
```
**Using FFUF:**
```bash
ffuf -u https://target.com/FUZZ -w common.txt -s -json -mc 200,301 \
  | jq -r '.results[].url' \
  | find-comments -unique
```

## ⚙️ Options

|Flag|Description|
|---|---|
|`-u <url>`|Target URL to scan.|
|`-f <file>`|File containing a list of URLs to scan.|
|`-o <file>`|Output results to a file (`.txt`, `.html`, `.xml`, `.md`).|
|`-chrome`|Use Headless Chrome (slower, but renders JS apps).|
|`-unique`|Global deduplication. Shows a specific comment only once per session.|
|`-no-css`|Ignore comments inside CSS files (reduces design-related noise).|
|`-c <int>`|Concurrency level (Default: 20 workers).|
|`-t <int>`|Request timeout in seconds (Default: 10).|
|`-q`|Quiet mode (Only writes to output file, no terminal output).|

## 🧪 Testing

![Test Lab output](./assets/test-output.png)

![Test Lab output 2](./assets/test-output2.png)

![Exported HTML file](./assets/HTML_report.png)

## 📝 License
MIT License
