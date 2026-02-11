package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"golang.org/x/net/html"
)

const (
	MaxBodySize = 5 * 1024 * 1024
	DefaultUA   = "Mozilla/5.0 (Security-Assessment/1.0) find-comments/1.0"
)

var (
	reBlock  = regexp.MustCompile(`/\*[\s\S]*?\*/`)
	reSingle = regexp.MustCompile(`(?m)\s*//.*`)
	reHash   = regexp.MustCompile(`(?m)^\s*#.*`)
	// Regex to detect separator lines (e.g. "----------------")
	reSeparator = regexp.MustCompile(`^[-=*_.:\s]+$`)
)

// Fetcher Logic
func fetchStatic(client *http.Client, url string, cfg Config) (string, string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil { return "", "", err }
	
	req.Header.Set("User-Agent", DefaultUA)
	if cfg.Headers != "" {
		parts := strings.Split(cfg.Headers, ";")
		for _, part := range parts {
			kv := strings.SplitN(strings.TrimSpace(part), ":", 2)
			if len(kv) == 2 { req.Header.Set(strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])) }
		}
	}

	resp, err := client.Do(req)
	if err != nil { return "", "", err }
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))

	if ct != "" && (strings.Contains(ct, "image") || strings.Contains(ct, "video") || strings.Contains(ct, "pdf") || strings.Contains(ct, "audio") || strings.Contains(ct, "font")) {
		return "", ct, fmt.Errorf("binary content")
	}

	u := strings.ToLower(url)
	if (strings.HasSuffix(u, ".js") || strings.HasSuffix(u, ".map") || strings.HasSuffix(u, ".css")) && strings.Contains(ct, "text/html") {
		return "", ct, fmt.Errorf("soft 404 detected")
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodySize))
	return string(b), ct, err
}

func fetchDynamic(url string, cfg Config) (string, string, error) {
	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, time.Duration(cfg.Timeout+5)*time.Second)
	defer cancel()
	var res string
	err := chromedp.Run(ctx, chromedp.Navigate(url), chromedp.WaitVisible("body", chromedp.ByQuery), chromedp.OuterHTML("html", &res))
	return res, "text/html", err
}

// Analysis Logic
func analyzeContent(body, contentType string) []CommentResult {
	var comments []CommentResult

	// Detect type
	cType := "HTML"
	if strings.Contains(contentType, "javascript") || strings.Contains(contentType, "json") {
		cType = "JS"
	} else if strings.Contains(contentType, "css") {
		cType = "CSS"
	}

	// 1. If it's a code file (JS/CSS), scan directly without HTML tokenization
	if cType == "JS" || cType == "CSS" {
		for _, c := range extractCodeComments(body, cType) {
			if !isNoise(c) {
				comments = append(comments, CommentResult{Type: cType, Content: c})
			}
		}
		return comments
	}

	// 2. HTML Tokenization
	z := html.NewTokenizer(strings.NewReader(body))
	inScript, inStyle := false, false

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return comments
		case html.CommentToken:
			raw := strings.TrimSpace(string(z.Text()))
			if !isNoise(raw) {
				comments = append(comments, CommentResult{Type: "HTML", Content: raw})
			}
		case html.StartTagToken:
			tag := getTagName(z)
			if tag == "script" { inScript = true } else if tag == "style" { inStyle = true }
		case html.EndTagToken:
			tag := getTagName(z)
			if tag == "script" { inScript = false } else if tag == "style" { inStyle = false }
		case html.TextToken:
			if inScript {
				for _, c := range extractCodeComments(string(z.Text()), "JS") {
					if !isNoise(c) {
						comments = append(comments, CommentResult{Type: "JS", Content: c})
					}
				}
			} else if inStyle {
				for _, c := range extractCodeComments(string(z.Text()), "CSS") {
					if !isNoise(c) {
						comments = append(comments, CommentResult{Type: "CSS", Content: c})
					}
				}
			}
		}
	}
}

func getTagName(z *html.Tokenizer) string {
	name, _ := z.TagName()
	return string(name)
}

// Extract comments and CLEAN them (remove /*, //, #)
func extractCodeComments(text, cType string) []string {
	var results []string
	
	// Block Comments /* ... */
	for _, m := range reBlock.FindAllString(text, -1) {
		// Clean up the comment syntax to check content pureness
		cleaned := strings.TrimPrefix(m, "/*")
		cleaned = strings.TrimSuffix(cleaned, "*/")
		cleaned = strings.TrimSpace(cleaned)
		results = append(results, cleaned)
	}
	
	// Single Line // ... 
	for _, m := range reSingle.FindAllString(text, -1) {
		trimmed := strings.TrimSpace(m)
		// Protocol filter
		if strings.HasPrefix(trimmed, "//www.") || strings.HasPrefix(trimmed, "//localhost") { continue }
		if strings.Contains(m, "://") || strings.Contains(m, "http") { continue }
		
		// Clean syntax
		cleaned := strings.TrimPrefix(trimmed, "//")
		cleaned = strings.TrimSpace(cleaned)
		results = append(results, cleaned)
	}

	// Hash # ... (Only if NOT JS/CSS)
	if cType != "JS" && cType != "CSS" {
		for _, m := range reHash.FindAllString(text, -1) {
			cleaned := strings.TrimPrefix(strings.TrimSpace(m), "#")
			cleaned = strings.TrimSpace(cleaned)
			results = append(results, cleaned)
		}
	}
	
	return results
}

// --- ENHANCED NOISE FILTER ---
func isNoise(s string) bool {
	// 1. Length Filter
	if len(s) < 4 { return true }

	// 2. Separator Filter (Lines that are just "--------" or "======")
	if reSeparator.MatchString(s) { return true }

	// 3. Keyword Filter
	lower := strings.ToLower(s)
	
	noiseKeywords := []string{
		// Legal & Standard Headers
		"copyright", "rights reserved", "license", "author:",
		"sourceurl=", "sourcemappingurl=", "sourceMappingURL=",
		"all rights reserved", "generated by", "auto-generated",
		
		// Tech Stack Noise (The new additions)
		"breakpoint:", "template shortcode", "custom css", "global classes",
		"start of", "end of", "display:none", "visibility:hidden",
		"wp-block", "yoast seo", "elementor", "bricks", 
		
		// Code Logic / Minification
		"function(", "var ", "const ", "let ", "return ",
		"preserve-3d", "webkit", "moz-transform", "ms-transform",
		"text/javascript", "text/css", "application/json",
		
		// Browser/Parser Artifacts
		"<![cdata[", "]]>", "?xml", "!doctype", "w3.org", "xmlns",
		"google tag manager", "google analytics", "adobe dtm",
	}

	for _, k := range noiseKeywords {
		if strings.Contains(lower, k) {
			return true
		}
	}

	// Filter out font-face base64 blobs
	if strings.Contains(lower, "base64") { return true }
	
	// Filter out specific CSS ID selectors that might have slipped through
	if strings.HasPrefix(s, "#") && !strings.Contains(s, " ") { return true } 

	return false
}
