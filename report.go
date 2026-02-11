package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	ColorGreen  = "\033[1;32m"
	ColorRed    = "\033[1;31m"
	ColorYellow = "\033[1;33m"
	ColorBlue   = "\033[1;34m"
	ColorReset  = "\033[0m"
)

type PageResult struct {
	URL      string          `xml:"url,attr"`
	Comments []CommentResult `xml:"comment"`
}

func fileWriterRoutine(results <-chan PageResult, wg *sync.WaitGroup, cfg Config) {
	defer wg.Done()
	
	// Global deduplication map (Hash -> bool)
	seenGlobal := make(map[string]bool)

	var f *os.File
	var err error
	var ext string

	if cfg.OutputFile != "" {
		f, err = os.Create(cfg.OutputFile)
		if err != nil {
			fmt.Printf("[!] output error: %v\n", err)
			return
		}
		defer f.Close()
		ext = strings.ToLower(filepath.Ext(cfg.OutputFile))
		writeHeader(f, ext)
	}

	for page := range results {
		var uniqueComments []CommentResult

		// --- DEDUPLICATION LOGIC ---
		for _, c := range page.Comments {
			if cfg.GlobalUnique {
				// Global mode: Check against EVERYTHING seen so far
				hash := hashComment(c.Content)
				if !seenGlobal[hash] {
					seenGlobal[hash] = true
					uniqueComments = append(uniqueComments, c)
				}
			} else {
				// Standard mode: Comments are already unique per-page from worker
				uniqueComments = append(uniqueComments, c)
			}
		}

		// If GlobalUnique is on, the page might become empty (all comments seen before).
		// Only write if there's something new to show.
		if len(uniqueComments) > 0 {
			
			// 1. Write to Terminal
			if !cfg.Quiet {
				printTerminal(page.URL, uniqueComments)
			}

			// 2. Write to File
			if f != nil {
				// Create a temporary page struct with filtered comments
				tempPage := PageResult{URL: page.URL, Comments: uniqueComments}
				writePage(f, ext, tempPage)
			}
		}
	}

	if f != nil {
		writeFooter(f, ext)
	}
}

func hashComment(s string) string {
	h := sha1.New()
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}

func writeHeader(f *os.File, ext string) {
	switch ext {
	case ".html": f.WriteString(htmlHeader)
	case ".xml":  f.WriteString("<report>\n")
	case ".md":   f.WriteString("# 🔍 Find-Comments Report\n\n")
	}
}

func writePage(f *os.File, ext string, page PageResult) {
	switch ext {
	case ".html":
		f.WriteString(fmt.Sprintf(`<div class="card"><h3>🔗 <a href="%s">%s</a></h3>`, page.URL, page.URL))
		for _, c := range page.Comments {
			badgeClass := "badge-html"
			if c.Type == "JS" { badgeClass = "badge-js" }
			if c.Type == "CSS" { badgeClass = "badge-css" }
			safeContent := html.EscapeString(c.Content)
			f.WriteString(fmt.Sprintf(`<div class="comment"><span class="badge %s">%s</span><pre>%s</pre></div>`, 
				badgeClass, c.Type, safeContent))
		}
		f.WriteString("</div>\n")
	case ".xml":
		output, _ := xml.MarshalIndent(page, "  ", "  ")
		f.WriteString(string(output) + "\n")
	case ".md":
		f.WriteString(fmt.Sprintf("### 🔗 %s\n", page.URL))
		for _, c := range page.Comments {
			lang := "html"
			if c.Type == "JS" { lang = "javascript" } else if c.Type == "CSS" { lang = "css" }
			f.WriteString(fmt.Sprintf("- **[%s]**\n```%s\n%s\n```\n", c.Type, lang, c.Content))
		}
		f.WriteString("\n---\n")
	default: // .txt
		f.WriteString(fmt.Sprintf("URL: %s\n", page.URL))
		for _, c := range page.Comments {
			clean := strings.ReplaceAll(c.Content, "\n", " ")
			f.WriteString(fmt.Sprintf("[%s] %s\n", c.Type, clean))
		}
		f.WriteString("--------------------------------------------------\n")
	}
}

func writeFooter(f *os.File, ext string) {
	if ext == ".html" { f.WriteString(htmlFooter) }
	if ext == ".xml"  { f.WriteString("</report>") }
}

func printTerminal(url string, comments []CommentResult) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n%s━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━%s\n", ColorBlue, ColorReset))
	sb.WriteString(fmt.Sprintf("%sURL:%s %s\n", ColorBlue, ColorReset, url))
	for _, c := range comments {
		typeColor := ColorYellow
		if c.Type == "JS" { typeColor = ColorRed }
		if c.Type == "CSS" { typeColor = ColorGreen }
		clean := strings.ReplaceAll(c.Content, "\n", " ")
		if len(clean) > 120 { clean = clean[:117] + "..." }
		sb.WriteString(fmt.Sprintf("  %s[%s]%s %s\n", typeColor, c.Type, ColorReset, clean))
	}
	fmt.Print(sb.String())
}

const htmlHeader = `<!DOCTYPE html><html><head><meta charset="UTF-8"><style>body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;background:#f4f4f9;color:#333;padding:20px}h1{text-align:center;color:#2c3e50}.card{background:#fff;border-radius:8px;padding:20px;margin-bottom:20px;box-shadow:0 2px 5px rgba(0,0,0,.05)}.card h3{margin-top:0;font-size:16px;word-break:break-all}.card a{color:#3498db;text-decoration:none}.comment{border-left:3px solid #eee;padding-left:10px;margin:10px 0}.badge{font-size:10px;font-weight:700;padding:2px 6px;border-radius:4px;color:#fff;vertical-align:middle}.badge-html{background:#f39c12}.badge-js{background:#e74c3c}.badge-css{background:#27ae60}pre{background:#f8f9fa;padding:10px;border-radius:4px;overflow-x:auto;font-size:12px;margin-top:5px;white-space:pre-wrap;word-wrap:break-word}</style><title>Scan Results</title></head><body><h1>🔍 Scan Results</h1>`
const htmlFooter = `</body></html>`
