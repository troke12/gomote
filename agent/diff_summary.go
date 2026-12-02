package main

import (
	"bytes"
	"context"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type DiffSummary struct {
	FilesChanged int    `json:"files_changed"`
	Insertions   int    `json:"insertions"`
	Deletions    int    `json:"deletions"`
	Stat         string `json:"stat,omitempty"`
}

func gitDiffSummary(cwd string, timeout time.Duration) (*DiffSummary, bool) {
	if cwd == "" || !isGitRepo(cwd) {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--shortstat")
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		// Include staged+unstaged? shortstat on no args shows unstaged; also check staged.
	}
	unstaged := strings.TrimSpace(string(out))

	ctx2, cancel2 := context.WithTimeout(context.Background(), timeout)
	defer cancel2()
	cmd2 := exec.CommandContext(ctx2, "git", "diff", "--stat", "--no-color")
	cmd2.Dir = cwd
	statOut, _ := cmd2.Output()

	// Also staged
	ctx3, cancel3 := context.WithTimeout(context.Background(), timeout)
	defer cancel3()
	cmd3 := exec.CommandContext(ctx3, "git", "diff", "--cached", "--shortstat")
	cmd3.Dir = cwd
	stagedOut, _ := cmd3.Output()
	ctx4, cancel4 := context.WithTimeout(context.Background(), timeout)
	defer cancel4()
	cmd4 := exec.CommandContext(ctx4, "git", "diff", "--cached", "--stat", "--no-color")
	cmd4.Dir = cwd
	stagedStat, _ := cmd4.Output()

	files, ins, del := parseShortStat(unstaged)
	sf, si, sd := parseShortStat(strings.TrimSpace(string(stagedOut)))
	if sf == 0 && files == 0 && len(bytes.TrimSpace(statOut)) == 0 && len(bytes.TrimSpace(stagedStat)) == 0 {
		return &DiffSummary{}, true
	}
	summary := &DiffSummary{FilesChanged: files + sf, Insertions: ins + si, Deletions: del + sd}
	stat := strings.TrimSpace(string(statOut))
	if ss := strings.TrimSpace(string(stagedStat)); ss != "" {
		if stat != "" {
			stat += "\n" + ss
		} else {
			stat = ss
		}
	}
	if len(stat) > 4000 {
		stat = stat[:4000] + "\n…truncated…"
	}
	summary.Stat = stat
	return summary, true
}

func isGitRepo(cwd string) bool {
	cmd := exec.Command("git", "-C", cwd, "rev-parse", "--is-inside-work-tree")
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

func parseShortStat(s string) (files, ins, del int) {
	// e.g. " 3 files changed, 42 insertions(+), 7 deletions(-)"
	parts := strings.Split(s, ",")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		fields := strings.Fields(p)
		if len(fields) < 2 {
			continue
		}
		n, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		if strings.Contains(p, "file") {
			files = n
		} else if strings.Contains(p, "insertion") {
			ins = n
		} else if strings.Contains(p, "deletion") {
			del = n
		}
	}
	return
}

// GET /api/sessions/{id}/diff?max_bytes=...
func handleSessionDiff(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess := manager.Find(id)
	if sess == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	maxBytes := 200 << 10
	if v := r.URL.Query().Get("max_bytes"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1024<<10 {
			maxBytes = n
		}
	}
	if !isGitRepo(sess.Cwd) {
		writeJSON(w, map[string]any{"cwd": sess.Cwd, "git": false, "diff": ""})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--no-color", "--unified=3")
	cmd.Dir = sess.Cwd
	out, _ := cmd.Output()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	cmd2 := exec.CommandContext(ctx2, "git", "diff", "--cached", "--no-color", "--unified=3")
	cmd2.Dir = sess.Cwd
	staged, _ := cmd2.Output()
	diff := string(out)
	if len(staged) > 0 {
		if diff != "" {
			diff += "\n"
		}
		diff += string(staged)
	}
	truncated := false
	if len(diff) > maxBytes {
		diff = diff[:maxBytes]
		truncated = true
	}
	writeJSON(w, map[string]any{"cwd": sess.Cwd, "git": true, "diff": diff, "truncated": truncated})
}
