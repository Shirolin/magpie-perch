//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const tbActivityPollInterval = 300 * time.Millisecond

type magpieTraceEnvelope struct {
	Routes []magpieTraceRoute `json:"routes"`
}

type magpieTraceRoute struct {
	Provider string `json:"provider"`
	Done     *bool  `json:"done"`
	Tries    []struct {
		ID   string `json:"id"`
		Done *bool  `json:"done"`
	} `json:"tries"`
}

// parseTraceWorkStates reads Magpie's /v1/magpie/trace routes. A route whose
// done flag is still false is an in-flight gateway request; the cell of the
// provider it is routed through shows the busy arc while it streams.
func parseTraceWorkStates(body []byte) map[string]string {
	var env magpieTraceEnvelope
	if json.Unmarshal(body, &env) != nil {
		return nil
	}
	states := map[string]string{}
	for _, route := range env.Routes {
		if route.Done == nil || *route.Done {
			continue
		}
		provider := strings.ToLower(strings.TrimSpace(route.Provider))
		if provider == "" {
			for i := len(route.Tries) - 1; i >= 0; i-- {
				try := route.Tries[i]
				if try.Done != nil && !*try.Done {
					provider = strings.ToLower(strings.TrimSpace(try.ID))
					break
				}
			}
		}
		if provider != "" {
			states[provider] = "busy"
		}
	}
	if len(states) == 0 {
		return nil
	}
	return states
}

func (a *perchApp) fetchTraceWorkStates(ctx context.Context) (map[string]string, error) {
	a.mu.Lock()
	client := a.client
	fixture := a.fixturePath
	a.mu.Unlock()
	if client == nil || fixture != "" {
		return nil, nil
	}
	base := strings.TrimRight(client.BaseURL, "/")
	tctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(tctx, http.MethodGet, base+"/v1/magpie/trace", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MagpiePerch/0.1")
	httpClient := client.HTTP
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return parseTraceWorkStates(body), nil
}

func tbSameWorkStates(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (rt *taskbarRuntime) workState(provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return ""
	}
	rt.activityMu.Lock()
	state := rt.workStates[provider]
	rt.activityMu.Unlock()
	return state
}

func (rt *taskbarRuntime) hasWorkActivity() bool {
	rt.activityMu.Lock()
	active := len(rt.workStates) > 0
	rt.activityMu.Unlock()
	return active
}

// watchActivity polls Magpie's local trace for in-flight gateway requests and
// the local Cursor/Codex stores for active agent turns, repainting the strip
// when a provider starts or stops working.
func (rt *taskbarRuntime) watchActivity(ctx context.Context) {
	t := time.NewTicker(tbActivityPollInterval)
	defer t.Stop()
	var cache tbLocalActivityCache
	var localStates, traceStates, states map[string]string
	var lastLocal, lastTrace time.Time
	var activeBefore bool
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if rt.stopped.Load() {
			return
		}
		if !rt.shown.Load() {
			rt.activityMu.Lock()
			changed := len(rt.workStates) > 0
			if changed {
				rt.workStates = nil
			}
			rt.activityMu.Unlock()
			if changed {
				mygo.RunOnMain(func() {
					if !rt.stopped.Load() {
						rt.renderStrip()
					}
				})
			}
			lastLocal = time.Time{}
			continue
		}
		now := time.Now()
		if lastLocal.IsZero() || now.Sub(lastLocal) >= 2*time.Second {
			lastLocal = now
			localStates = cache.update(now)
		}
		// Active work refreshes the trace every tick so busy/waiting marks end
		// promptly; idle backs off to 750ms to avoid constant HTTP polling.
		if activeBefore || lastTrace.IsZero() || now.Sub(lastTrace) >= 750*time.Millisecond {
			traceStates, _ = rt.app.fetchTraceWorkStates(ctx)
			lastTrace = time.Now()
		}
		if rt.stopped.Load() {
			return
		}
		states = mergeWorkStates(localStates, traceStates)
		activeBefore = len(states) > 0
		rt.activityMu.Lock()
		changed := !tbSameWorkStates(rt.workStates, states)
		if changed {
			rt.workStates = states
		}
		rt.activityMu.Unlock()
		if changed {
			mygo.RunOnMain(func() {
				if !rt.stopped.Load() {
					rt.renderStrip()
				}
			})
		}
	}
}

// tbActivitySpin matches codenotch's busy arc: a 28% arc advancing one twelfth
// of a turn every 0.1 s (1.2 s per revolution).
func tbActivitySpin(seconds float64) float64 {
	phase := math.Mod(seconds/1.2, 1)
	if phase < 0 {
		phase++
	}
	return math.Floor(phase*12) / 12
}

// tbActivityPulse matches codenotch's waiting ring: six steps down from 1 to
// 0.25 and six steps back over 1.1 s.
func tbActivityPulse(seconds float64) float32 {
	phase := math.Mod(seconds/1.1, 1)
	if phase < 0 {
		phase++
	}
	half := math.Mod(phase*2, 1)
	step := math.Floor(half*6) / 6
	if phase < 0.5 {
		return float32(1 - 0.75*step)
	}
	return float32(0.25 + 0.75*step)
}

// mergeWorkStates combines local agent activity with Magpie's gateway trace;
// waiting wins over busy when both know a provider.
func mergeWorkStates(local, trace map[string]string) map[string]string {
	if len(local) == 0 && len(trace) == 0 {
		return nil
	}
	out := make(map[string]string, len(local)+len(trace))
	for _, src := range []map[string]string{local, trace} {
		for k, v := range src {
			k = strings.ToLower(strings.TrimSpace(k))
			v = strings.ToLower(strings.TrimSpace(v))
			if k == "" || v == "" {
				continue
			}
			if v == "waiting" || out[k] == "" {
				out[k] = v
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// tbLocalActivityCache avoids re-querying the Cursor and Codex databases until
// their files (or WAL sidecars) change, like codenotch's DbCache.
type tbLocalActivityCache struct {
	cursorSig, codexSig string
	cursor, codex       map[string]string
}

func tbFileSig(path string) string {
	if path == "" {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	var walMod int64
	if wal, err := os.Stat(path + "-wal"); err == nil {
		walMod = wal.ModTime().UnixNano()
	}
	return fmt.Sprintf("%d:%d:%d", st.Size(), st.ModTime().UnixNano(), walMod)
}

func (c *tbLocalActivityCache) update(now time.Time) map[string]string {
	cursorPath := ""
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		cursorPath = filepath.Join(appdata, "Cursor", "User", "globalStorage", "state.vscdb")
	}
	if sig := tbFileSig(cursorPath); sig == "" {
		c.cursorSig, c.cursor = "", nil
	} else if sig != c.cursorSig {
		if states, err := tbCursorWorkStates(cursorPath); err == nil {
			c.cursorSig, c.cursor = sig, states
		}
	}

	codexPath := ""
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		codexPath = filepath.Join(home, ".codex", "thread_history_1.sqlite")
	}
	if sig := tbFileSig(codexPath); sig == "" {
		c.codexSig, c.codex = "", nil
	} else if sig != c.codexSig {
		if states, err := tbCodexWorkStates(codexPath, now); err == nil {
			c.codexSig, c.codex = sig, states
		}
	}
	return mergeWorkStates(c.cursor, c.codex)
}

type tbCursorComposerHeader struct {
	ComposerID      string   `json:"composerId"`
	BlockingActions bool     `json:"hasBlockingPendingActions"`
	PendingPlan     bool     `json:"hasPendingPlan"`
	UnfinishedRunAt *float64 `json:"unfinishedRunAt"`
}

// tbParseCursorHeaders reads Cursor's composerHeaders JSON rows: a pending
// action or plan is waiting on the user; an unfinished run is busy.
func tbParseCursorHeaders(values []string) map[string]string {
	state := ""
	for _, raw := range values {
		var h tbCursorComposerHeader
		if json.Unmarshal([]byte(raw), &h) != nil || h.ComposerID == "" {
			continue
		}
		if h.BlockingActions || h.PendingPlan {
			return map[string]string{"cursor": "waiting"}
		}
		if h.UnfinishedRunAt != nil {
			state = "busy"
		}
	}
	if state == "" {
		return nil
	}
	return map[string]string{"cursor": state}
}

func tbCursorWorkStates(path string) (map[string]string, error) {
	db, err := tbSQLiteOpen(path, true)
	if err != nil {
		return nil, err
	}
	defer db.close()
	rows, err := db.query("SELECT value FROM composerHeaders WHERE isArchived = 0 ORDER BY recency DESC LIMIT 40")
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		if len(row) > 0 {
			values = append(values, row[0])
		}
	}
	return tbParseCursorHeaders(values), nil
}

func tbParseSQLiteNumber(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if strings.ContainsAny(raw, ".eE") {
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return 0, false
		}
		return int64(f), true
	}
	i, err := strconv.ParseInt(raw, 10, 64)
	return i, err == nil
}

// tbParseCodexTurnState applies codenotch's freshness and item-type rules to
// one inProgress desktop turn.
func tbParseCodexTurnState(startedRaw, lastRaw, itemType string, nowMs int64) string {
	started, ok := tbParseSQLiteNumber(startedRaw)
	if !ok || started <= 0 {
		return ""
	}
	if started <= 10_000_000_000 {
		started *= 1000
	}
	last := started
	if v, ok := tbParseSQLiteNumber(lastRaw); ok && v > 0 {
		last = v
	}
	if nowMs-last > 10*60_000 && nowMs-started > 2*60_000 {
		return ""
	}
	lt := strings.ToLower(itemType)
	if strings.Contains(lt, "approval") || strings.Contains(lt, "permission") || strings.Contains(lt, "request_user") || strings.Contains(lt, "requestuser") {
		return "waiting"
	}
	return "busy"
}

func tbCodexWorkStates(path string, now time.Time) (map[string]string, error) {
	db, err := tbSQLiteOpen(path, true)
	if err != nil {
		return nil, err
	}
	defer db.close()
	rows, err := db.query("SELECT thread_id, turn_id, started_at FROM thread_turns WHERE status = 'inProgress' ORDER BY started_at DESC LIMIT 8")
	scoped := err == nil
	if err != nil {
		rows, err = db.query("SELECT thread_id, started_at FROM thread_turns WHERE status = 'inProgress' ORDER BY started_at DESC LIMIT 8")
		if err != nil {
			return nil, err
		}
	}
	nowMs := now.UnixMilli()
	busy := false
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		tid := strings.TrimSpace(row[0])
		if tid == "" {
			continue
		}
		startedRaw := row[1]
		turnID := ""
		if scoped {
			if len(row) < 3 {
				continue
			}
			turnID = strings.TrimSpace(row[1])
			startedRaw = row[2]
		}
		lastRaw, itemType := "", ""
		escaped := strings.ReplaceAll(tid, "'", "''")
		q := "SELECT created_at_ms, item_type FROM thread_items WHERE thread_id = '" + escaped + "'"
		if scoped && turnID != "" {
			q += " AND turn_id = '" + strings.ReplaceAll(turnID, "'", "''") + "'"
		}
		q += " ORDER BY created_at_ms DESC LIMIT 1"
		if lr, err := db.query(q); err == nil && len(lr) > 0 && len(lr[0]) >= 2 {
			lastRaw, itemType = lr[0][0], lr[0][1]
		}
		switch tbParseCodexTurnState(startedRaw, lastRaw, itemType, nowMs) {
		case "waiting":
			return map[string]string{"codex": "waiting"}, nil
		case "busy":
			busy = true
		}
	}
	if !busy {
		return nil, nil
	}
	return map[string]string{"codex": "busy"}, nil
}
