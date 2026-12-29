//go:build windows

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func benchTaskbarStripRuntime() (*taskbarRuntime, int, int) {
	cells := []notchCell{
		{Key: "codex-1", Provider: "codex", Title: "Codex Pro", PctText: "68%", Pct: 0.68, Used: 0.32, HasReading: true, HasSecond: true, SecondPct: 0.74, SecondUsed: 0.26},
		{Key: "claude-1", Provider: "claude", Title: "Claude Max", PctText: "42%", Pct: 0.42, Used: 0.58, HasReading: true, HasSecond: true, SecondPct: 0.51, SecondUsed: 0.49},
		{Key: "cursor-1", Provider: "cursor", Title: "Cursor Pro", PctText: "85%", Pct: 0.85, Used: 0.15, HasReading: true, HasSecond: true, SecondPct: 0.90, SecondUsed: 0.10},
		{Key: "gemini-1", Provider: "gemini", Title: "Gemini Ultra", PctText: "19%", Pct: 0.19, Used: 0.81, HasReading: true, HasSecond: true, SecondPct: 0.33, SecondUsed: 0.67},
	}
	snap := taskbarSnapshot{
		Mode:       "left",
		Scale:      1.5,
		WeeklyRing: "outside",
		WeeklyDash: true,
		Watch:      0.2,
		Crit:       0.1,
		Cells:      cells,
	}
	rt := &taskbarRuntime{
		snap:       snap,
		text:       newTbTextEngine(),
		dark:       true,
		dpi:        1.5,
		icons:      tbIconCache{},
		workStates: map[string]string{"codex": "busy", "cursor": "waiting"},
	}
	w, h := 480, 72
	return rt, w, h
}

func benchTaskbarCardRuntime() (*taskbarRuntime, int, int) {
	rows := make([]notchCardWindow, 0, 12)
	for i := 0; i < 6; i++ {
		rows = append(rows, notchCardWindow{
			Label:     "5h Rolling Window",
			ResetText: "2h 14m · 14:30",
			PctText:   "68%",
			UsedText:  "剩余 68% · 已用 32%",
			Pct:       0.68,
			Used:      0.32,
			HasBar:    true,
		})
	}
	for i := 0; i < 6; i++ {
		rows = append(rows, notchCardWindow{
			Group:     "weekly",
			Label:     "Weekly Model Quota",
			ResetText: "3d 5h · 周五 08:00",
			PctText:   "42%",
			UsedText:  "剩余 42% · 已用 58%",
			Pct:       0.42,
			Used:      0.58,
			HasBar:    true,
		})
	}
	cell := notchCell{
		Key:      "codex-1",
		Provider: "codex",
		Title:    "Codex Pro · user@example.com",
		Subtitle: "Plan: Pro · Updated 12s ago",
		Notes:    []string{"Pace: on track for this cycle"},
		PctText:  "68%",
		Windows:  rows,
	}
	snap := taskbarSnapshot{
		Mode:       "left",
		Scale:      1.5,
		WeeklyRing: "outside",
		Watch:      0.2,
		Crit:       0.1,
		Cells:      []notchCell{cell},
	}
	rt := &taskbarRuntime{
		snap:    snap,
		text:    newTbTextEngine(),
		dark:    true,
		dpi:     1.5,
		cardIdx: 0,
		icons:   tbIconCache{},
	}
	w, fullH := taskbarCardSize(snap, cell, rt.dpi, rt.text)
	viewH := fullH * 3 / 4
	rt.cardMaxScroll = fullH - viewH
	tail := int(math.Round(notchTailLen * 1.5 * rt.dpi))
	return rt, w, viewH + tail
}

func BenchmarkTaskbarStripDrawAndWrite(b *testing.B) {
	rt, w, h := benchTaskbarStripRuntime()
	defer rt.text.release()
	c := newTbCanvas(w, h)
	surf := newTbBitmapSurface()
	defer surf.release()
	if !surf.ensure(w, h) {
		b.Fatal("surf.ensure failed")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.reset(w, h)
		drawTaskbarStrip(rt, w, h, c)
		c.writeTo(surf)
	}
}

func BenchmarkTaskbarStripColdDrawAndWrite(b *testing.B) {
	rt, w, h := benchTaskbarStripRuntime()
	defer rt.text.release()
	c := newTbCanvas(w, h)
	surf := newTbBitmapSurface()
	defer surf.release()
	if !surf.ensure(w, h) {
		b.Fatal("surf.ensure failed")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rt.stripBaseKey = 0
		rt.stripBasePx = nil
		c.reset(w, h)
		drawTaskbarStrip(rt, w, h, c)
		c.writeTo(surf)
	}
}

func BenchmarkTaskbarCardDrawAndWrite(b *testing.B) {
	rt, w, h := benchTaskbarCardRuntime()
	defer rt.text.release()
	c := newTbCanvas(w, h)
	surf := newTbBitmapSurface()
	defer surf.release()
	if !surf.ensure(w, h) {
		b.Fatal("surf.ensure failed")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rt.cardScroll = (i * 12) % max(1, rt.cardMaxScroll)
		c.reset(w, h)
		drawTaskbarCard(rt, w, h, false, float64(w)/2, c)
		c.writeTo(surf)
	}
}

func BenchmarkTaskbarPrimitives(b *testing.B) {
	b.Run("fillRoundRect_card", func(b *testing.B) {
		c := newTbCanvas(554, 700)
		col := tbColor{28, 28, 30}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			c.fillRoundRect(0, 0, 554, 700, 27, col, 1)
		}
	})
	b.Run("strokeRoundRect_group", func(b *testing.B) {
		c := newTbCanvas(554, 700)
		col := tbColor{80, 80, 90}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			c.strokeRoundRect(24, 120, 506, 320, 15, 2.25, col, 1)
		}
	})
	b.Run("strokeArcs_dashed", func(b *testing.B) {
		c := newTbCanvas(480, 72)
		spans := tbDashedSpans(31, 0.74, 1)
		col := tbColor{100, 220, 140}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			c.strokeArcs(36, 36, 31, 1.2, spans, false, col, 0.85)
		}
	})
	b.Run("fillPolygon_tail", func(b *testing.B) {
		c := newTbCanvas(554, 700)
		poly := tbTailPolygon(277, 650, 1, 2.25)
		col := tbColor{28, 28, 30}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			c.fillPolygon(poly, col, 1)
		}
	})
	b.Run("text_draw", func(b *testing.B) {
		c := newTbCanvas(480, 72)
		te := newTbTextEngine()
		defer te.release()
		col := tbColor{240, 240, 245}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			te.draw(c, "68%", 64, 0, 56, 72, 22, 600, taskbarFontFaceSemibold(), 0, false, col, 1)
		}
	})
	b.Run("writeTo_card", func(b *testing.B) {
		c := newTbCanvas(554, 700)
		surf := newTbBitmapSurface()
		defer surf.release()
		surf.ensure(554, 700)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			c.dirty = tbRect{0, 0, 554, 700}
			c.dirtyValid = true
			c.writeTo(surf)
		}
	})
}

func BenchmarkBuildCalendarAndNotch(b *testing.B) {
	raw, err := os.ReadFile(filepath.Join("..", "fixtures", "quotas.sample.json"))
	if err != nil {
		b.Skip(err)
	}
	var env struct {
		Accounts []AccountQuota `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		b.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	b.Run("BuildCalendarMonth", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = BuildCalendarMonth(env.Accounts, now, now, 20)
		}
	})
	b.Run("BuildNotchCells", func(b *testing.B) {
		m := RenderModel{
			Accounts:    env.Accounts,
			Now:         now,
			Lang:        "zh",
			PercentMode: "remaining",
		}
		spec := resolveNotchToneSpec("ramp", 70, 90, 20)
		pal := notchPaletteFor(NotchSnapshot{})
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = buildNotchCells(m, now, spec, pal)
		}
	})
}

func BenchmarkTaskbarReassertVsApplyLayout(b *testing.B) {
	b.Run("FullApplyLayoutWork", func(b *testing.B) {
		rt, sw, sh := benchTaskbarStripRuntime()
		defer rt.text.release()
		cardRt, cw, ch := benchTaskbarCardRuntime()
		defer cardRt.text.release()

		stripCanv := newTbCanvas(sw, sh)
		stripSurf := newTbBitmapSurface()
		defer stripSurf.release()
		if !stripSurf.ensure(sw, sh) {
			b.Fatal("stripSurf.ensure failed")
		}

		cardCanv := newTbCanvas(cw, ch)
		cardSurf := newTbBitmapSurface()
		defer cardSurf.release()
		if !cardSurf.ensure(cw, ch) {
			b.Fatal("cardSurf.ensure failed")
		}

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			rt.dark = tbSystemDark()
			stripCanv.reset(sw, sh)
			drawTaskbarStrip(rt, sw, sh, stripCanv)
			stripCanv.writeTo(stripSurf)

			cardRt.dark = rt.dark
			cardCanv.reset(cw, ch)
			drawTaskbarCard(cardRt, cw, ch, false, float64(cw)/2, cardCanv)
			cardCanv.writeTo(cardSurf)
		}
	})

	b.Run("LightweightReassertZOrder", func(b *testing.B) {
		oldIsWindow := tbIsWindowFn
		defer func() { tbIsWindowFn = oldIsWindow }()
		tbIsWindowFn = func(uintptr) bool { return true }

		rt := &taskbarRuntime{
			visible:     true,
			stripHwnd:   0x101,
			stripParent: 0x999,
			cardHwnd:    0x202,
			cardVisible: true,
		}
		msg := tbLayoutMsg{
			enabled: true,
			parent:  0x999,
			width:   480,
			height:  72,
			dpi:     1.5,
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			rt.reassertZOrder(msg)
		}
	})
}

func BenchmarkNotchBackdropProbe(b *testing.B) {
	bounds := mygo.Rectangle{X: 1560, Y: 200, Width: notchVertW, Height: notchLong}
	pts := notchBackdropSamplePoints(bounds, "right", 1.0)

	b.Run("SequentialGetPixel_8pts", func(b *testing.B) {
		b.ReportAllocs()
		var sink float64
		for i := 0; i < b.N; i++ {
			var sum float64
			n := 0
			for _, pt := range pts {
				if lum, ok := screenLuminanceAt(pt.X, pt.Y); ok {
					sum += lum
					n++
				}
			}
			if n > 0 {
				sink = sum / float64(n)
			}
		}
		_ = sink
	})

	b.Run("BatchedBitBlt_8pts", func(b *testing.B) {
		var sampler winBackdropSampler
		defer sampler.release()
		b.ReportAllocs()
		var sink float64
		for i := 0; i < b.N; i++ {
			if lum, ok := sampler.sample(pts); ok {
				sink = lum
			}
		}
		_ = sink
	})
}
