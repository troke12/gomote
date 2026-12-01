package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"
)

const (
	// pairTTL bounds how long a pairing code is valid.
	pairTTL = 2 * time.Minute
	// pairMaxOutstanding caps concurrent codes from one agent.
	pairMaxOutstanding = 16
	// pairAttemptsPerMinute is the brute-force budget per tailnet peer.
	pairAttemptsPerMinute = 5
	// pairCodeLen is 8 symbols from pairAlphabet (~40 bits).
	pairCodeLen = 8
)

// pairAlphabet omits I, O, 0 and 1: codes are read aloud and typed by hand.
const pairAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// Pairing state is process-wide, like the event hub and ticket store.
var (
	pairing      *pairStore
	pairDevice   string
	pairHostAddr string
	pairPort     int
	pairAttempts = newAttemptLimiter()
)

// pairStore holds single-use codes created by `gomote-agent pair`.
// The CLI runs as a separate process, so it asks the running agent for a
// code over the loopback listener instead of sharing memory.
type pairStore struct {
	mu    sync.Mutex
	codes map[string]time.Time
}

func newPairStore() *pairStore {
	return &pairStore{codes: map[string]time.Time{}}
}

// issue purges expired codes and mints a new one.
func (p *pairStore) issue() (string, time.Duration, bool) {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for c, exp := range p.codes {
		if now.After(exp) {
			delete(p.codes, c)
		}
	}
	if len(p.codes) >= pairMaxOutstanding {
		return "", 0, false
	}
	code := newPairCode()
	for {
		if _, exists := p.codes[code]; !exists {
			break
		}
		code = newPairCode()
	}
	p.codes[code] = now.Add(pairTTL)
	return code, pairTTL, true
}

// redeem burns a code. Unknown, expired and malformed codes all look the
// same to the caller.
func (p *pairStore) redeem(input string) bool {
	code := normalizePairCode(input)
	if len(code) != pairCodeLen {
		return false
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	match := ""
	for c, exp := range p.codes {
		if now.After(exp) {
			delete(p.codes, c)
			continue
		}
		if subtle.ConstantTimeCompare([]byte(c), []byte(code)) == 1 {
			match = c
		}
	}
	if match == "" {
		return false
	}
	delete(p.codes, match)
	return true
}

// newPairCode returns 8 characters from a 32-symbol alphabet (~40 bits).
func newPairCode() string {
	b := make([]byte, pairCodeLen)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is fatal for security-sensitive state.
		panic(err)
	}
	out := make([]byte, len(b))
	for i, v := range b {
		out[i] = pairAlphabet[int(v)%len(pairAlphabet)]
	}
	return string(out)
}

// normalizePairCode accepts "abcd-efgh", "abcd efgh" and "ABCDEFGH".
func normalizePairCode(s string) string {
	r := strings.NewReplacer("-", "", " ", "", "\t", "")
	return r.Replace(strings.ToUpper(strings.TrimSpace(s)))
}

// displayPairCode groups the code for reading aloud: ABCD-EFGH.
func displayPairCode(code string) string {
	if len(code) != 8 {
		return code
	}
	return code[:4] + "-" + code[4:]
}

// validPairHost rejects values that would break the deep link.
func validPairHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.ContainsAny(host, " \t\r\n/\\?&#") {
		return false
	}
	if strings.HasPrefix(host, "-") || strings.HasPrefix(host, ".") {
		return false
	}
	return true
}

// advertisedHost is the address the phone should use: the configured bind
// when it is concrete, otherwise the auto-detected tailnet IP.
func advertisedHost(bind string) string {
	switch bind {
	case "", "0.0.0.0", "::", "127.0.0.1", "localhost":
		if detected := defaultBind(); detected != "127.0.0.1" {
			return detected
		}
		if host, err := os.Hostname(); err == nil && host != "" {
			return host
		}
		return "127.0.0.1"
	default:
		return bind
	}
}

func buildPairURL(host string, port int, code string) string {
	q := url.Values{}
	q.Set("host", host)
	q.Set("port", strconv.Itoa(port))
	q.Set("code", code)
	return "gomote://pair?" + q.Encode()
}

// pairTicket is what the agent tells the CLI to print.
type pairTicket struct {
	Code             string `json:"code"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
	DeviceName       string `json:"device_name"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	URL              string `json:"url"`
}

// pairResult is the exchange result. The token is the agent's bearer
// token, so the response must never be cached.
type pairResult struct {
	DeviceName string `json:"device_name"`
	Token      string `json:"token"`
	Version    string `json:"version"`
}

// POST /internal/pair — loopback + bearer. Mints the code the CLI shows.
func handlePairIssue(w http.ResponseWriter, r *http.Request) {
	if pairing == nil {
		http.Error(w, "pairing is not configured", http.StatusServiceUnavailable)
		return
	}
	host := r.URL.Query().Get("host")
	if host == "" {
		host = pairHostAddr
	}
	if !validPairHost(host) {
		http.Error(w, "invalid host", http.StatusBadRequest)
		return
	}
	code, ttl, ok := pairing.issue()
	if !ok {
		http.Error(w, "too many outstanding pairing codes", http.StatusTooManyRequests)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, pairTicket{
		Code:             code,
		ExpiresInSeconds: int(ttl.Seconds()),
		DeviceName:       pairDevice,
		Host:             host,
		Port:             pairPort,
		URL:              buildPairURL(host, pairPort, code),
	})
}

// POST /api/pair — the only unauthenticated API: trade a single-use code
// for the bearer token. Rate limited per peer, codes are burnt on use.
func handlePairRedeem(w http.ResponseWriter, r *http.Request) {
	if pairing == nil {
		http.Error(w, "pairing is not configured", http.StatusServiceUnavailable)
		return
	}
	if !pairAttempts.allow(peerHost(r), pairAttemptsPerMinute, time.Minute) {
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !pairing.redeem(req.Code) {
		// Deliberately identical for unknown, expired and used codes.
		http.Error(w, "invalid or expired pairing code", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, pairResult{
		DeviceName: pairDevice,
		Token:      authToken,
		Version:    version,
	})
}

// runPair asks the running agent for a code and prints the QR.
func runPair(args []string) int {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	host := fs.String("host", "", "address the phone should use (default: tailnet bind)")
	asJSON := fs.Bool("json", false, "print the pairing payload as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg := loadConfig()
	if cfg.BearerToken == "" {
		fmt.Fprintln(os.Stderr, "pair: no bearer token configured")
		return 1
	}
	port := cfg.HookPort
	if port == 0 {
		port = defaultHookPort
	}

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/internal/pair", port)
	if *host != "" {
		endpoint += "?host=" + url.QueryEscape(*host)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pair:", err)
		return 1
	}
	req.Header.Set("Authorization", "Bearer "+cfg.BearerToken)

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pair: agent not reachable on 127.0.0.1:%d (%v)\n", port, err)
		fmt.Fprintln(os.Stderr, "pair: start `gomote-agent` first")
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		fmt.Fprintf(os.Stderr, "pair: agent returned %s: %s\n", resp.Status, strings.TrimSpace(string(body)))
		return 1
	}

	var tk pairTicket
	if err := json.NewDecoder(resp.Body).Decode(&tk); err != nil {
		fmt.Fprintln(os.Stderr, "pair: bad response:", err)
		return 1
	}

	if *asJSON {
		out, _ := json.MarshalIndent(tk, "", "  ")
		fmt.Println(string(out))
		return 0
	}

	fmt.Printf("Pair with %s\n\n", tk.DeviceName)
	if err := printQR(os.Stdout, tk.URL); err != nil {
		fmt.Fprintln(os.Stderr, "pair: could not draw QR:", err)
	}
	fmt.Printf("\n  link:  %s\n", tk.URL)
	fmt.Printf("  code:  %s\n", displayPairCode(tk.Code))
	fmt.Printf("  valid: %d seconds, single use\n\n", tk.ExpiresInSeconds)
	fmt.Println("Scan in GoMote: Add agent -> Scan QR (or paste the link).")
	return 0
}

// printQR draws the code as an ANSI QR: real black/white modules so phone
// cameras read it on both light and dark terminals.
func printQR(out io.Writer, text string) error {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return err
	}
	const quiet = 2
	width := (code.Size + 2*quiet) * 2
	cell := "  "
	if width > 100 {
		cell = " " // one column per module on narrow terminals
	}
	for y := -quiet; y < code.Size+quiet; y++ {
		var b strings.Builder
		for x := -quiet; x < code.Size+quiet; x++ {
			dark := false
			if x >= 0 && y >= 0 && x < code.Size && y < code.Size {
				dark = code.Black(x, y)
			}
			if dark {
				b.WriteString("\x1b[40m")
			} else {
				b.WriteString("\x1b[47m")
			}
			b.WriteString(cell)
		}
		b.WriteString("\x1b[0m")
		fmt.Fprintln(out, b.String())
	}
	return nil
}

// ---- attempt limiting -------------------------------------------------

// attemptLimiter allows N attempts per key per rolling window. Separate
// from postLimit because pairing needs a count, not a single timestamp.
type attemptLimiter struct {
	mu sync.Mutex
	m  map[string]*attemptWindow
}

type attemptWindow struct {
	count int
	reset time.Time
}

func newAttemptLimiter() *attemptLimiter {
	return &attemptLimiter{m: map[string]*attemptWindow{}}
}

func (l *attemptLimiter) allow(key string, max int, window time.Duration) bool {
	if max <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.m) > 1024 {
		for k, w := range l.m {
			if now.After(w.reset) {
				delete(l.m, k)
			}
		}
	}
	w, ok := l.m[key]
	if !ok || now.After(w.reset) {
		l.m[key] = &attemptWindow{count: 1, reset: now.Add(window)}
		return true
	}
	if w.count >= max {
		return false
	}
	w.count++
	return true
}

// peerHost is the address without the port, for rate-limit keys.
func peerHost(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
