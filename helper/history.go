package main

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	historyVersion      = 1
	maxPointsPerSeries  = 96
	maxHistorySeries    = 120
	historySampleMinGap = 5 * time.Minute
	historyMinFlushGap  = 2 * time.Minute
)

// HistoryPoint is one timestamped remaining-percentage observation for a quota window.
type HistoryPoint struct {
	T int64   `json:"t"` // Unix seconds
	R float64 `json:"r"` // Remaining percentage [0, 100]
}

// HistorySeries stores observations for a single (account pin + window name) cycle.
type HistorySeries struct {
	ResetAt int64          `json:"resetAt,omitempty"`
	Updated int64          `json:"updated,omitempty"`
	Points  []HistoryPoint `json:"points"`
}

type historyFile struct {
	Version int                      `json:"version"`
	Series  map[string]HistorySeries `json:"series"`
}

// HistoryKey builds the canonical storage key for one account window's burn-down series.
func HistoryKey(pin, windowName string) string {
	return strings.ToLower(strings.TrimSpace(pin)) + "|" + strings.ToLower(strings.TrimSpace(windowName))
}

// HistoryStore keeps lightweight local burn-down snapshots from existing ?kept=1 polls
// so the HUD can render Magpie-style actual-vs-pace curves without extra gateway requests.
type HistoryStore struct {
	mu        sync.Mutex
	path      string
	series    map[string]HistorySeries
	dirty     bool
	lastFlush time.Time
	rev       uint64
	cacheRev  uint64
	cache     map[string][]HistoryPoint
	hasCache  bool
}

func NewHistoryStore(path string) *HistoryStore {
	hs := &HistoryStore{
		path:   strings.TrimSpace(path),
		series: make(map[string]HistorySeries),
	}
	hs.load()
	return hs
}

func (h *HistoryStore) load() {
	if h.path == "" {
		return
	}
	raw, err := os.ReadFile(h.path)
	if err != nil {
		return
	}
	var doc historyFile
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Series == nil {
		return
	}
	for k, s := range doc.Series {
		if len(s.Points) == 0 {
			continue
		}
		if len(s.Points) > maxPointsPerSeries {
			s.Points = trimHistoryPoints(s.Points, maxPointsPerSeries)
		}
		h.series[k] = s
	}
	if len(h.series) > 0 {
		h.rev++
	}
}

// Record ingests one quota snapshot, automatically detecting cycle resets and deduplicating steady samples.
func (h *HistoryStore) Record(accounts []AccountQuota, now time.Time) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	nowUnix := now.Unix()
	changed := false

	for _, a := range accounts {
		if strings.TrimSpace(a.Error) != "" {
			continue
		}
		pin := a.StableKey()
		if pin == "" {
			continue
		}
		for _, w := range a.Windows {
			if !w.HasPercentBar() || strings.TrimSpace(w.NotReadSince) != "" {
				continue
			}
			key := HistoryKey(pin, w.Name)
			rem := math.Round(w.ClampedRemaining()*10) / 10

			var resetUnix int64
			if rt, ok := ParseRFC3339(w.ResetsAt); ok {
				resetUnix = rt.Unix()
			}

			s := h.series[key]

			// Detect cycle reset: resetsAt moved forward by >5m, or remaining jumped up by >=20%.
			resetDetected := false
			if s.ResetAt > 0 && resetUnix > s.ResetAt+300 {
				resetDetected = true
			} else if len(s.Points) > 0 && rem-s.Points[len(s.Points)-1].R >= 20 {
				resetDetected = true
			}
			if resetDetected {
				s.Points = nil
			}
			if resetUnix > 0 {
				s.ResetAt = resetUnix
			}

			appendPoint := false
			if len(s.Points) == 0 {
				appendPoint = true
			} else {
				last := s.Points[len(s.Points)-1]
				if nowUnix < last.T {
					continue
				}
				if math.Abs(rem-last.R) >= 1.0 || time.Duration(nowUnix-last.T)*time.Second >= historySampleMinGap {
					appendPoint = true
				}
			}

			if appendPoint {
				s.Points = append(s.Points, HistoryPoint{T: nowUnix, R: rem})
				if len(s.Points) > maxPointsPerSeries {
					s.Points = trimHistoryPoints(s.Points, maxPointsPerSeries)
				}
				s.Updated = nowUnix
				h.series[key] = s
				h.dirty = true
				changed = true
			}
		}
	}

	if len(h.series) > maxHistorySeries {
		h.pruneExcessLocked()
		h.dirty = true
		changed = true
	}
	if changed {
		h.rev++
	}
	return changed
}

func (h *HistoryStore) pruneExcessLocked() {
	type kv struct {
		key     string
		updated int64
	}
	list := make([]kv, 0, len(h.series))
	for k, s := range h.series {
		list = append(list, kv{key: k, updated: s.Updated})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].updated > list[j].updated })
	for i := maxHistorySeries; i < len(list); i++ {
		delete(h.series, list[i].key)
	}
}

// trimHistoryPoints keeps the earliest cycle anchor and the most recent tail points.
func trimHistoryPoints(pts []HistoryPoint, maxLen int) []HistoryPoint {
	if len(pts) <= maxLen || maxLen < 2 {
		return pts
	}
	out := make([]HistoryPoint, 0, maxLen)
	out = append(out, pts[0])
	out = append(out, pts[len(pts)-(maxLen-1):]...)
	return out
}

// Snapshot returns a read-only copy of all series points safe for concurrent UI rendering.
// Repeated calls without a history change reuse the cached copy.
func (h *HistoryStore) Snapshot() map[string][]HistoryPoint {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.series) == 0 {
		return nil
	}
	if h.hasCache && h.cacheRev == h.rev {
		return h.cache
	}
	out := make(map[string][]HistoryPoint, len(h.series))
	for k, s := range h.series {
		cp := make([]HistoryPoint, len(s.Points))
		copy(cp, s.Points)
		out[k] = cp
	}
	h.cache, h.cacheRev, h.hasCache = out, h.rev, true
	return out
}

// FlushIfDue persists dirty history at most once per minGap.
func (h *HistoryStore) FlushIfDue(now time.Time, minGap time.Duration) {
	if h == nil || h.path == "" {
		return
	}
	h.mu.Lock()
	if !h.dirty || (!h.lastFlush.IsZero() && now.Sub(h.lastFlush) < minGap) {
		h.mu.Unlock()
		return
	}
	doc := h.buildFileLocked()
	h.dirty = false
	h.lastFlush = now
	path := h.path
	h.mu.Unlock()
	_ = WriteJSONAtomic(path, doc)
}

// Flush forces an immediate atomic write if dirty (e.g. on clean shutdown).
func (h *HistoryStore) Flush() {
	if h == nil || h.path == "" {
		return
	}
	h.mu.Lock()
	if !h.dirty {
		h.mu.Unlock()
		return
	}
	doc := h.buildFileLocked()
	h.dirty = false
	h.lastFlush = time.Now()
	path := h.path
	h.mu.Unlock()
	_ = WriteJSONAtomic(path, doc)
}

func (h *HistoryStore) buildFileLocked() historyFile {
	cp := make(map[string]HistorySeries, len(h.series))
	for k, s := range h.series {
		pts := make([]HistoryPoint, len(s.Points))
		copy(pts, s.Points)
		s.Points = pts
		cp[k] = s
	}
	return historyFile{Version: historyVersion, Series: cp}
}
