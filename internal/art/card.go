// Package art renders a local editorial image, including a legible punchline,
// without sharing a private draft or requiring an image-generation key.
package art

import (
	"bytes"
	"image/png"
	"math"
	"strings"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func Render(title, punch string) []byte {
	d := gg.NewContext(1320, 640)
	ink, cream, blue := "#122F36", "#FFF7DE", "#A5D7CE"
	bold, _ := truetype.Parse(gobold.TTF)
	regular, _ := truetype.Parse(goregular.TTF)
	font := func(size float64, b bool) {
		f := regular
		if b {
			f = bold
		}
		d.SetFontFace(truetype.NewFace(f, &truetype.Options{Size: size}))
	}
	fill := func(color string) { d.SetHexColor(color); d.Fill() }
	shape := func(color string) {
		d.SetHexColor(color)
		d.FillPreserve()
		d.SetHexColor(ink)
		d.SetLineWidth(7)
		d.Stroke()
	}
	rect := func(x, y, w, h, r float64, color string) { d.DrawRoundedRectangle(x, y, w, h, r); shape(color) }
	dot := func(x, y, r float64, color string) { d.DrawCircle(x, y, r); fill(color) }
	line := func(x, y, u, v, s float64, c string) {
		d.SetHexColor(c)
		d.SetLineWidth(s)
		d.DrawLine(x, y, u, v)
		d.Stroke()
	}
	scene := sceneFor(title, punch)
	paper, grain, accent, shade := scene.palette()
	d.SetHexColor(paper)
	d.Clear()
	for x := 10.; x < 1320; x += 16 {
		for y := 10.; y < 640; y += 16 {
			dot(x, y, 1, grain)
		}
	}
	d.DrawCircle(1060, 302, 338)
	fill(accent)
	for x := 724.; x < 1320; x += 11 {
		for y := 8.; y < 640; y += 11 {
			if math.Hypot(x-1060, y-302) < 332 {
				dot(x, y, 1.4, shade)
			}
		}
	}
	font(25, true)
	d.SetHexColor(ink)
	d.DrawString("OFFICE  /  HOURS", 65, 84)
	line(308, 74, 610, 74, 3, ink)
	// Keep copy compact enough for an accessible LinkedIn thumbnail.
	draw := func(text string, y, maxSize, maxLines float64, weight bool) {
		text = strings.Join(strings.Fields(text), " ")
		for s := maxSize; s > 12; s -= 2 {
			font(s, weight)
			ls := d.WordWrap(text, 588)
			// A single unbroken word can exceed the entire print area.
			// A mid-word line break beats losing the caption altogether.
			if s <= 25 {
				if width, _ := d.MeasureString(text); width > 588 && !strings.Contains(text, " ") {
					letters := []rune(text)
					ls = []string{string(letters[:len(letters)/2]), string(letters[len(letters)/2:])}
				}
			}
			fit := float64(len(ls)) <= maxLines
			for _, l := range ls {
				w, _ := d.MeasureString(l)
				if w > 594 {
					fit = false
				}
			}
			if !fit {
				continue
			}
			d.SetHexColor(ink)
			for i, l := range ls {
				d.DrawString(l, 62, y+s*float64(i)*1.03)
			}
			break
		}
	}
	draw(title, 253, 103, 2, true)
	line(66, 401, 165, 401, 9, accent)
	draw(punch, 500, 51, 2, false)
	if scene != robot {
		scene.draw(d, font, shape, fill, rect, dot, line)
	} else {
		// A self-satisfied office robot with its own sign-off stamp.
		d.DrawEllipse(1025, 590, 260, 30)
		fill(ink)
		rect(879, 364, 299, 202, 52, blue)
		rect(937, 362, 166, 63, 15, cream)
		d.Push()
		d.RotateAbout(-0.09, 1000, 224)
		line(1003, 123, 1003, 57, 9, ink)
		d.DrawCircle(1003, 54, 24)
		shape(cream)
		rect(778, 178, 457, 100, 24, blue)
		rect(817, 110, 382, 251, 61, cream)
		rect(849, 152, 318, 133, 40, ink)
		for _, x := range []float64{931, 1085} {
			d.SetHexColor(cream)
			d.SetLineWidth(13)
			d.DrawArc(x, 234, 29, math.Pi*1.1, math.Pi*1.9)
			d.Stroke()
		}
		line(985, 319, 1030, 319, 8, ink)
		d.Pop()
		d.Push()
		d.RotateAbout(-0.13, 972, 520)
		rect(761, 450, 425, 131, 12, cream)
		d.DrawRoundedRectangle(778, 465, 392, 101, 6)
		d.SetLineWidth(5)
		d.SetHexColor(accent)
		d.Stroke()
		font(58, true)
		d.SetHexColor(accent)
		d.DrawStringAnchored("APPROVED", 958, 512, .5, .5)
		d.Pop()
		for _, x := range []float64{764, 1171} {
			rect(x-34, 450, 83, 86, 28, blue)
			for i := 0.; i < 2; i++ {
				line(x-32, 479+i*24, x+18, 479+i*24, 5, ink)
			}
		}
	}
	for _, p := range [][2]float64{{736, 103}, {1233, 350}, {705, 374}} {
		x, y := p[0], p[1]
		d.MoveTo(x, y-38)
		d.LineTo(x+9, y-9)
		d.LineTo(x+28, y)
		d.LineTo(x+9, y+8)
		d.LineTo(x, y+38)
		d.LineTo(x-9, y+8)
		d.LineTo(x-28, y)
		d.LineTo(x-9, y-9)
		d.ClosePath()
		shape(cream)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, d.Image())
	return buf.Bytes()
}
