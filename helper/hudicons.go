package main

import (
	"math"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// Fluent 12 regular paths, drawn for the 12px HUD size.
const (
	fluentHourglass12 = "M8.553 1c.804 0 1.554.672 1.43 1.567c-.192 1.386-.753 2.134-1.27 2.645c-.172.17-.718.514-.718.788s.546.618.718.788c.517.51 1.078 1.26 1.27 2.645c.124.895-.626 1.567-1.43 1.567H3.44c-.804 0-1.554-.672-1.43-1.567c.192-1.385.753-2.134 1.27-2.645c.173-.17.718-.513.718-.788s-.545-.618-.718-.788c-.517-.51-1.078-1.26-1.27-2.645C1.886 1.672 2.636 1 3.44 1zM3.44 2c-.3 0-.467.233-.44.43c.156 1.127.59 1.683.983 2.071c.436.43 1.015.817 1.015 1.499s-.58 1.069-1.015 1.499c-.392.388-.827.944-.983 2.07c-.027.198.14.43.44.431h5.113c.3 0 .468-.233.44-.43c-.156-1.127-.59-1.683-.983-2.071c-.436-.43-1.015-.815-1.015-1.499s.58-1.069 1.015-1.499c.393-.388.827-.944.983-2.07c.028-.198-.14-.43-.44-.431z"
	fluentRefresh12   = "M8.966 6.453c.038-.248.238-.453.489-.453c.3 0 .549.246.508.544A4 4 0 1 1 9 3.354V2.5a.5.5 0 0 1 1 0v2a.5.5 0 0 1-.5.5h-2a.5.5 0 0 1 0-1h.736a3 3 0 1 0 .73 2.453"
)

func renderFluentIcon(r ui.Rect, d string, evenOdd bool) *ui.Path {
	side := min(r.W, r.H)
	scale := side / 12
	ox := r.X + (r.W-side)/2
	oy := r.Y + (r.H-side)/2
	path := parseSVGPath(d, ox, oy, scale)
	if evenOdd {
		path.FillRule(ui.EvenOdd)
	}
	return path
}

func parseSVGPath(d string, ox, oy, scale float32) *ui.Path {
	path := &ui.Path{}
	i := 0
	cmd := byte(0)
	var cx, cy, sx, sy float64
	var pcx, pcy float64
	prevCubic := false

	mapX := func(x float64) float32 { return ox + float32(x)*scale }
	mapY := func(y float64) float32 { return oy + float32(y)*scale }

	skip := func() {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\n' || d[i] == '\t') {
			i++
		}
	}
	isCmd := func(c byte) bool {
		return unicode.IsLetter(rune(c))
	}
	readNum := func() float64 {
		skip()
		start := i
		if i < len(d) && (d[i] == '+' || d[i] == '-') {
			i++
		}
		for i < len(d) && d[i] >= '0' && d[i] <= '9' {
			i++
		}
		if i < len(d) && d[i] == '.' {
			i++
			for i < len(d) && d[i] >= '0' && d[i] <= '9' {
				i++
			}
		}
		if start == i {
			return 0
		}
		n := 0.0
		frac := 0.0
		div := 1.0
		sign := 1.0
		j := start
		if d[j] == '+' || d[j] == '-' {
			if d[j] == '-' {
				sign = -1
			}
			j++
		}
		dot := false
		for j < i {
			if d[j] == '.' {
				dot = true
				j++
				continue
			}
			if dot {
				div *= 10
				frac = frac*10 + float64(d[j]-'0')
			} else {
				n = n*10 + float64(d[j]-'0')
			}
			j++
		}
		return sign * (n + frac/div)
	}
	readFlag := func() bool {
		skip()
		if i < len(d) && (d[i] == '0' || d[i] == '1') {
			v := d[i] == '1'
			i++
			return v
		}
		return readNum() != 0
	}

	for {
		skip()
		if i >= len(d) {
			break
		}
		if isCmd(d[i]) {
			cmd = d[i]
			i++
		} else if cmd == 0 {
			break
		}
		rel := cmd >= 'a' && cmd <= 'z'
		switch cmd {
		case 'M', 'm':
			x, y := readNum(), readNum()
			if rel {
				x += cx
				y += cy
			}
			cx, cy, sx, sy = x, y, x, y
			path.MoveTo(mapX(cx), mapY(cy))
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
			prevCubic = false
		case 'L', 'l':
			x, y := readNum(), readNum()
			if rel {
				x += cx
				y += cy
			}
			cx, cy = x, y
			path.LineTo(mapX(cx), mapY(cy))
			prevCubic = false
		case 'H', 'h':
			x := readNum()
			if rel {
				x += cx
			}
			cx = x
			path.LineTo(mapX(cx), mapY(cy))
			prevCubic = false
		case 'V', 'v':
			y := readNum()
			if rel {
				y += cy
			}
			cy = y
			path.LineTo(mapX(cx), mapY(cy))
			prevCubic = false
		case 'C', 'c':
			x1, y1 := readNum(), readNum()
			x2, y2 := readNum(), readNum()
			x, y := readNum(), readNum()
			if rel {
				x1 += cx
				y1 += cy
				x2 += cx
				y2 += cy
				x += cx
				y += cy
			}
			path.CubeTo(mapX(x1), mapY(y1), mapX(x2), mapY(y2), mapX(x), mapY(y))
			pcx, pcy = x2, y2
			cx, cy = x, y
			prevCubic = true
		case 'S', 's':
			x2, y2 := readNum(), readNum()
			x, y := readNum(), readNum()
			if rel {
				x2 += cx
				y2 += cy
				x += cx
				y += cy
			}
			x1, y1 := cx, cy
			if prevCubic {
				x1 = 2*cx - pcx
				y1 = 2*cy - pcy
			}
			path.CubeTo(mapX(x1), mapY(y1), mapX(x2), mapY(y2), mapX(x), mapY(y))
			pcx, pcy = x2, y2
			cx, cy = x, y
			prevCubic = true
		case 'A', 'a':
			rx, ry := readNum(), readNum()
			rot := readNum()
			large := readFlag()
			sweep := readFlag()
			x, y := readNum(), readNum()
			if rel {
				x += cx
				y += cy
			}
			appendSVGArc(path, cx, cy, rx, ry, rot, large, sweep, x, y, mapX, mapY)
			cx, cy = x, y
			prevCubic = false
		case 'Z', 'z':
			path.Close()
			cx, cy = sx, sy
			prevCubic = false
		default:
			return path
		}
	}
	return path
}

func appendSVGArc(path *ui.Path, x1, y1, rx, ry, rot float64, large, sweep bool, x2, y2 float64, mapX, mapY func(float64) float32) {
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		path.LineTo(mapX(x2), mapY(y2))
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	phi := rot * math.Pi / 180
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx := (x1 - x2) / 2
	dy := (y1 - y2) / 2
	x1p := cosPhi*dx + sinPhi*dy
	y1p := -sinPhi*dx + cosPhi*dy
	lambda := (x1p*x1p)/(rx*rx) + (y1p*y1p)/(ry*ry)
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx *= s
		ry *= s
	}
	rx2, ry2 := rx*rx, ry*ry
	num := rx2*ry2 - rx2*y1p*y1p - ry2*x1p*x1p
	den := rx2*y1p*y1p + ry2*x1p*x1p
	coef := 0.0
	if den > 0 {
		coef = math.Sqrt(math.Max(0, num/den))
	}
	if large == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := coef * -ry * x1p / rx
	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)/2
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)/2
	theta1 := math.Atan2((y1p-cyp)/ry, (x1p-cxp)/rx)
	theta2 := math.Atan2((-y1p-cyp)/ry, (-x1p-cxp)/rx)
	delta := theta2 - theta1
	if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	} else if sweep && delta < 0 {
		delta += 2 * math.Pi
	}
	steps := int(math.Ceil(math.Abs(delta) / (math.Pi / 2)))
	if steps < 1 {
		steps = 1
	}
	step := delta / float64(steps)
	for n := 0; n < steps; n++ {
		a1 := theta1 + float64(n)*step
		a2 := a1 + step
		alpha := math.Sin(step) * (math.Sqrt(4+3*math.Tan(step/2)*math.Tan(step/2)) - 1) / 3
		p1x := math.Cos(a1)
		p1y := math.Sin(a1)
		p2x := math.Cos(a2)
		p2y := math.Sin(a2)
		c1x := cx + rx*(cosPhi*(p1x-alpha*p1y)-sinPhi*(p1y+alpha*p1x))
		c1y := cy + ry*(sinPhi*(p1x-alpha*p1y)+cosPhi*(p1y+alpha*p1x))
		c2x := cx + rx*(cosPhi*(p2x+alpha*p2y)-sinPhi*(p2y-alpha*p2x))
		c2y := cy + ry*(sinPhi*(p2x+alpha*p2y)+cosPhi*(p2y-alpha*p2x))
		ex := cx + rx*(cosPhi*p2x-sinPhi*p2y)
		ey := cy + ry*(sinPhi*p2x+cosPhi*p2y)
		path.CubeTo(mapX(c1x), mapY(c1y), mapX(c2x), mapY(c2y), mapX(ex), mapY(ey))
	}
}
