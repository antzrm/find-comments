package main

import (
	"bufio"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// --- SHARED STRUCTS ---

type Config struct {
	Chrome       bool
	OutputFile   string
	Quiet        bool
	Concurrency  int
	Timeout      int
	Headers      string
	GlobalUnique bool
	NoCSS        bool // <--- 1. Added Config Field
}

type CommentResult struct {
	Type    string `xml:"type,attr" json:"type"`
	Content string `xml:",chardata" json:"content"`
}

func main() {
	// Flags
	var urlFlag, fileFlag, outputFlag, headersFlag string
	var chromeFlag, quietFlag, uniqueFlag, noCSSFlag bool
	var concurrencyFlag, timeoutFlag int

	flag.Usage = func() {
		printBanner()
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "INPUT:\n  -u string\tSingle URL\n  -f string\tFile input\n  (stdin)\tPipe supported\n\n")
		fmt.Fprintf(os.Stderr, "OUTPUT:\n  -o string\tOutput file (.html, .md, .xml, .txt)\n  -q\t\tQuiet mode\n")
		fmt.Fprintf(os.Stderr, "  -unique\tGlobal Deduplication (Show each comment only once)\n")
		fmt.Fprintf(os.Stderr, "  -no-css\tSkip CSS comments (Reduces noise)\n\n") // <--- 2. Added Usage Text
		fmt.Fprintf(os.Stderr, "CONFIG:\n  -chrome\tHeadless Chrome\n  -c int\tConcurrency (def 20)\n  -t int\tTimeout (def 10)\n  -H string\tHeaders\n\n")
	}

	flag.StringVar(&urlFlag, "u", "", "")
	flag.StringVar(&fileFlag, "f", "", "")
	flag.StringVar(&outputFlag, "o", "", "")
	flag.StringVar(&headersFlag, "H", "", "")
	flag.BoolVar(&chromeFlag, "chrome", false, "")
	flag.BoolVar(&quietFlag, "q", false, "")
	flag.BoolVar(&uniqueFlag, "unique", false, "")
	flag.BoolVar(&noCSSFlag, "no-css", false, "") // <--- 3. Parse the Flag
	flag.IntVar(&concurrencyFlag, "c", 20, "")
	flag.IntVar(&timeoutFlag, "t", 10, "")
	flag.Parse()

	// Check Input Presence
	stat, _ := os.Stdin.Stat()
	hasPipe := (stat.Mode() & os.ModeCharDevice) == 0
	if urlFlag == "" && fileFlag == "" && !hasPipe {
		flag.Usage()
		os.Exit(0)
	}

	cfg := Config{
		Chrome: chromeFlag, OutputFile: outputFlag, Quiet: quietFlag,
		Concurrency: concurrencyFlag, Timeout: timeoutFlag, Headers: headersFlag,
		GlobalUnique: uniqueFlag,
		NoCSS:        noCSSFlag, // <--- 4. Pass Flag to Config
	}

	// Channels
	jobs := make(chan string, 100)
	resultsChan := make(chan PageResult, 100)
	var wg sync.WaitGroup
	var writerWg sync.WaitGroup

	// Start Writer
	writerWg.Add(1)
	go fileWriterRoutine(resultsChan, &writerWg, cfg)

	// Start Workers
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go worker(jobs, resultsChan, &wg, cfg)
	}

	// Feed Input
	if urlFlag != "" {
		jobs <- urlFlag
	} else if fileFlag != "" {
		f, _ := os.Open(fileFlag)
		scanFile(f, jobs)
		f.Close()
	} else if hasPipe {
		scanFile(os.Stdin, jobs)
	}

	close(jobs)
	wg.Wait()
	close(resultsChan)
	writerWg.Wait()

	if cfg.OutputFile != "" && !cfg.Quiet {
		fmt.Printf("\n%s[+] Done. Saved to %s%s\n", ColorGreen, cfg.OutputFile, ColorReset)
	}
}

func worker(jobs <-chan string, resultsChan chan<- PageResult, wg *sync.WaitGroup, cfg Config) {
	defer wg.Done()
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, MaxIdleConns: 100, MaxIdleConnsPerHost: 10}
	client := &http.Client{Transport: tr, Timeout: time.Duration(cfg.Timeout) * time.Second}

	for url := range jobs {
		var body, contentType string
		var err error
		
		if cfg.Chrome {
			body, contentType, err = fetchDynamic(url, cfg)
		} else {
			body, contentType, err = fetchStatic(client, url, cfg)
		}
		if err != nil { continue }

		// Pass Content-Type to scanner
		comments := analyzeContent(body, contentType)
		
		// Deduplicate & Filter
		seen := make(map[string]bool)
		var unique []CommentResult
		for _, c := range comments {
			// --- 5. THE CSS FILTER ---
			if cfg.NoCSS && c.Type == "CSS" {
				continue
			}

			if c.Content != "" && !seen[c.Content] {
				seen[c.Content] = true
				unique = append(unique, c)
			}
		}

		if len(unique) > 0 {
			resultsChan <- PageResult{URL: url, Comments: unique}
		}
	}
}

func scanFile(r io.Reader, jobs chan<- string) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		u := strings.TrimSpace(scanner.Text())
		if u != "" { jobs <- u }
	}
}

func printBanner() {
	fmt.Println(ColorBlue + `
    ______ _           __   ______                                  __      
   / ____/(_)___  ____/ /  / ____/___  ____ ___  ____ ___  ___  ____  / /______
  / /_   / / __ \/ __  /  / /   / __ \/ __ '__ \/ __ '__ \/ _ \/ __ \/ __/ ___/
 / __/  / / / / / /_/ /  / /___/ /_/ / / / / / / / / / / /  __/ / / / /_(__  ) 
/_/    /_/_/ /_/\__,_/   \____/\____/_/ /_/ /_/_/ /_/ /_/\___/_/ /_/\__/____/  
` + ColorReset)
}
