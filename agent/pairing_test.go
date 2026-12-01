package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPairCodeFormat(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		code := newPairCode()
		if len(code) != pairCodeLen {
			t.Fatalf("length = %d (%q)", len(code), code)
		}
		for _, r := range code {
			if !strings.ContainsRune(pairAlphabet, r) {
				t.Fatalf("code %q contains %q", code, r)
			}
		}
		if seen[code] {
			t.Fatalf("duplicate code %q", code)
		}
		seen[code] = true
	}
	if got := displayPairCode("ABCD2345"); got != "ABCD-2345" {
		t.Fatalf("display = %q", got)
	}
}

func TestPairCodeNormalize(t *testing.T) {
	cases := map[string]string{
		" abcd-2345 ": "ABCD2345",
		"ABCD 2345":   "ABCD2345",
		"abcd2345":    "ABCD2345",
		"ABCD\t2345":  "ABCD2345",
	}
	for in, want := range cases {
		if got := normalizePairCode(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPairStoreRedeemOnce(t *testing.T) {
	p := newPairStore()
	code, ttl, ok := p.issue()
	if !ok || ttl != pairTTL || len(code) != pairCodeLen {
		t.Fatalf("issue = %q %v %v", code, ttl, ok)
	}
	if !p.redeem(displayPairCode(strings.ToLower(code))) {
		t.Fatal("redeem with display formatting must succeed")
	}
	if p.redeem(code) {
		t.Fatal("code must be single use")
	}
	if p.redeem("ZZZZZZZZ") {
		t.Fatal("unknown code must fail")
	}
	if p.redeem("short") {
		t.Fatal("malformed code must fail")
	}
}

func TestPairStoreExpiryAndCap(t *testing.T) {
	p := newPairStore()
	code, _, ok := p.issue()
	if !ok {
		t.Fatal("issue failed")
	}
	p.mu.Lock()
	p.codes[code] = time.Now().Add(-time.Second)
	p.mu.Unlock()
	if p.redeem(code) {
		t.Fatal("expired code must fail")
	}

	for i := 0; i < pairMaxOutstanding; i++ {
		if _, _, ok := p.issue(); !ok {
			t.Fatalf("issue %d refused below the cap", i)
		}
	}
	if _, _, ok := p.issue(); ok {
		t.Fatal("issue above the cap must fail")
	}
}

func TestPairURL(t *testing.T) {
	raw := buildPairURL("100.101.102.103", 8090, "ABCD2345")
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "gomote" || u.Host != "pair" {
		t.Fatalf("url = %q", raw)
	}
	q := u.Query()
	if q.Get("host") != "100.101.102.103" || q.Get("port") != "8090" || q.Get("code") != "ABCD2345" {
		t.Fatalf("query = %v", q)
	}
}

func TestAdvertisedHost(t *testing.T) {
	if got := advertisedHost("100.64.1.2"); got != "100.64.1.2" {
		t.Fatalf("concrete bind = %q", got)
	}
	for _, bind := range []string{"", "0.0.0.0", "::", "127.0.0.1", "localhost"} {
		if got := advertisedHost(bind); got == "" || got == "0.0.0.0" || got == "::" {
			t.Fatalf("advertisedHost(%q) = %q", bind, got)
		}
	}
}

func TestAttemptLimiter(t *testing.T) {
	l := newAttemptLimiter()
	for i := 0; i < 5; i++ {
		if !l.allow("peer", 5, time.Minute) {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if l.allow("peer", 5, time.Minute) {
		t.Fatal("sixth attempt must be refused")
	}
	if !l.allow("other", 5, time.Minute) {
		t.Fatal("other peer must not be limited")
	}

	l.mu.Lock()
	l.m["peer"].reset = time.Now().Add(-time.Second)
	l.mu.Unlock()
	if !l.allow("peer", 5, time.Minute) {
		t.Fatal("window must reset")
	}
}

func TestPairIssueRequiresBearer(t *testing.T) {
	oldToken, oldPairing, oldDevice, oldHost, oldPort := authToken, pairing, pairDevice, pairHostAddr, pairPort
	authToken, pairing, pairDevice, pairHostAddr, pairPort = "tok", newPairStore(), "wsl", "100.64.1.2", 8090
	defer func() {
		authToken, pairing, pairDevice, pairHostAddr, pairPort = oldToken, oldPairing, oldDevice, oldHost, oldPort
	}()

	srv := httptest.NewServer(bearerAuth(http.HandlerFunc(handlePairIssue)))
	defer srv.Close()

	resp, err := http.Post(srv.URL, "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"?host=100.64.9.9", nil)
	req.Header.Set("Authorization", "Bearer tok")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var tk pairTicket
	if err := json.NewDecoder(resp.Body).Decode(&tk); err != nil {
		t.Fatal(err)
	}
	if tk.DeviceName != "wsl" || tk.Host != "100.64.9.9" || tk.Port != 8090 {
		t.Fatalf("ticket = %+v", tk)
	}
	if tk.ExpiresInSeconds != int(pairTTL.Seconds()) {
		t.Fatalf("ttl = %d", tk.ExpiresInSeconds)
	}
	if !strings.Contains(tk.URL, "code="+tk.Code) {
		t.Fatalf("url %q does not carry the code", tk.URL)
	}

	// Invalid hosts are refused before a code is minted.
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"?host=../etc", nil)
	req.Header.Set("Authorization", "Bearer tok")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid host status = %d", resp2.StatusCode)
	}
}

func TestPairRedeemFlow(t *testing.T) {
	oldToken, oldPairing, oldDevice, oldHost, oldPort := authToken, pairing, pairDevice, pairHostAddr, pairPort
	authToken, pairing, pairDevice, pairHostAddr, pairPort = "secret-token", newPairStore(), "wsl", "100.64.1.2", 8090
	pairAttempts = newAttemptLimiter()
	defer func() {
		authToken, pairing, pairDevice, pairHostAddr, pairPort = oldToken, oldPairing, oldDevice, oldHost, oldPort
		pairAttempts = newAttemptLimiter()
	}()

	srv := httptest.NewServer(http.HandlerFunc(handlePairRedeem))
	defer srv.Close()

	code, _, _ := pairing.issue()
	post := func(body string) *http.Response {
		t.Helper()
		resp, err := http.Post(srv.URL, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	resp := post(`{"code":"ZZZZZZZZ"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong code status = %d", resp.StatusCode)
	}
	resp = post(`not json`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad body status = %d", resp.StatusCode)
	}

	resp = post(`{"code":"` + displayPairCode(code) + `"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("redeem status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("cache-control = %q", resp.Header.Get("Cache-Control"))
	}
	var out pairResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Token != "secret-token" || out.DeviceName != "wsl" || out.Version != version {
		t.Fatalf("result = %+v", out)
	}

	// Replay must fail.
	resp2 := post(`{"code":"` + code + `"}`)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replay status = %d", resp2.StatusCode)
	}

	// Brute force: five attempts per minute per peer.
	statuses := []int{}
	for i := 0; i < pairAttemptsPerMinute+1; i++ {
		r := post(`{"code":"AAAAAAAA"}`)
		statuses = append(statuses, r.StatusCode)
		r.Body.Close()
	}
	last := statuses[len(statuses)-1]
	if last != http.StatusTooManyRequests {
		t.Fatalf("statuses = %v, want the last to be 429", statuses)
	}
}

func TestPrintQR(t *testing.T) {
	var buf bytes.Buffer
	if err := printQR(&buf, buildPairURL("100.64.1.2", 8090, "ABCD2345")); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "\x1b[40m") || !strings.Contains(out, "\x1b[47m") {
		t.Fatal("QR must use explicit black/white modules")
	}
	if rows := strings.Count(out, "\n"); rows < 20 {
		t.Fatalf("only %d rows", rows)
	}
	if !strings.Contains(out, "\x1b[0m\n") {
		t.Fatal("rows must reset the terminal colour")
	}
}
