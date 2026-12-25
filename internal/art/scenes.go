package art

import (
	"hash/fnv"
	"math"
	"strings"

	"github.com/fogleman/gg"
)

type scene int

const (
	robot scene = iota
	clock
	printer
	money
	mouse
)

func sceneFor(title, punch string) scene {
	label := strings.ToLower(title + " " + punch)
	// Prefer a visual gag about the actual caption. For an unfamiliar title
	// pick a stable scene so that revisiting the preview never changes it.
	for _, v := range []struct {
		s    scene
		cues string
	}{
		{robot, "peer reviewed|autonomous|bot|all checks|classifier|agent|neural"},
		{mouse, "mouse|click|works for everyone|cursor|keyboard|effortless|password|training portal"},
		{money, "trial|free|price|cost|pay|budget|cash|bill|revenue|funding|subscription|dollar"},
		{clock, "clock|slow|fast|instant|minute|second|hour|time|waiting|late|afternoon|deadline|day|week"},
		{printer, "print|form|paper|signature|life story|approval|ownership|manual|document|backup|spreadsheet|privacy"},
	} {
		for _, cue := range strings.Split(v.cues, "|") {
			if strings.Contains(label, cue) {
				return v.s
			}
		}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(label))
	return scene(h.Sum32() % 5)
}

func (s scene) palette() (string, string, string, string) {
	switch s {
	case clock:
		return "#FCCBBA", "#EDA892", "#E74B4D", "#CE3F49"
	case printer:
		return "#BBE8F2", "#91D2E5", "#5B75CF", "#455DBD"
	case money:
		return "#C0ECD7", "#9CD6BC", "#318D79", "#1C7868"
	case mouse:
		return "#DED5FF", "#C6B4FD", "#8161BF", "#6845B4"
	default:
		return "#FFE2A4", "#EEC888", "#FF623B", "#EA4B2D"
	}
}

func Alt(title, punch string) string {
	caption := []string{
		"A smiling robot holds an Approved sign.",
		"A worried alarm clock runs away on little legs.",
		"An exhausted printer spits out a mountain of paperwork.",
		"A banknote with wings flies away.",
		"A tangled computer mouse looks up at a giant pointer.",
	}
	return caption[sceneFor(title, punch)] + " The poster reads “" + title + "” and “" + punch + "”."
}

func (s scene) draw(d *gg.Context, font func(float64, bool), shape, fill func(string), rect func(float64, float64, float64, float64, float64, string), dot func(float64, float64, float64, string), line func(float64, float64, float64, float64, float64, string)) {
	const ink, ivory, lemon, coral, mint = "#122F36", "#FFF7DE", "#FFCA48", "#FF6943", "#95DBCD"
	circle := func(x, y, r float64, color string) { d.DrawCircle(x, y, r); shape(color) }
	polygon := func(color string, points ...float64) {
		d.MoveTo(points[0], points[1])
		for i := 2; i < len(points); i += 2 {
			d.LineTo(points[i], points[i+1])
		}
		d.ClosePath()
		shape(color)
	}
	slit := func(x, y, w float64) { line(x, y, x+w, y, 6, ink) }
	curve := func(x, y, a, b, c, e, u, v, w float64, color string) {
		d.MoveTo(x, y)
		d.CubicTo(a, b, c, e, u, v)
		d.SetLineWidth(w)
		d.SetHexColor(color)
		d.Stroke()
	}
	d.DrawEllipse(1012, 591, 211, 19)
	fill(ink)
	switch s {
	case clock:
		// Rubber-hose limbs in mid-stride, bells flying off the case.
		for _, a := range [][6]float64{{965, 430, 894, 540, 826, 500}, {1060, 410, 1172, 462, 1128, 540}} {
			line(a[0], a[1], a[2], a[3], 27, ink)
			line(a[2], a[3], a[4], a[5], 27, ink)
		}
		for _, a := range [][3]float64{{808, 509, 1.07}, {1146, 544, 0.38}} {
			d.Push()
			d.RotateAbout(a[2], a[0], a[1])
			x, y := a[0], a[1]
			rect(x-47, y-22, 99, 48, 22, lemon)
			slit(x-37, y+8, 78)
			d.Pop()
		}
		d.Push()
		d.RotateAbout(.12, 1005, 300)
		for _, v := range []float64{-1, 1} {
			x := 1005 + v*139
			d.Push()
			d.RotateAbout(v*.68, x, 139)
			line(x, 95, x, 194, 13, ink)
			circle(x, 72, 15, ivory)
			rect(x-72, 90, 144, 63, 32, lemon)
			rect(x-80, 135, 160, 19, 9, ivory)
			d.Pop()
		}
		circle(1005, 292, 188, lemon)
		circle(1005, 292, 162, ivory)
		for i := 0; i < 12; i++ {
			a := float64(i) * math.Pi / 6
			line(1005+130*math.Sin(a), 292+130*math.Cos(a), 1005+148*math.Sin(a), 292+148*math.Cos(a), 7, ink)
		}
		for _, x := range []float64{964, 1046} {
			d.DrawEllipse(x, 248, 20, 30)
			shape(ivory)
			dot(x+9, 251, 10, ink)
		}
		line(1005, 292, 911, 295, 12, ink)
		line(1005, 292, 1114, 326, 12, ink)
		circle(1005, 292, 15, coral)
		curve(968, 370, 985, 338, 1025, 338, 1042, 370, 11, ink)
		d.Pop()
		for i := 0.; i < 3; i++ {
			slit(722+i*9, 238+i*34, 53)
		}
	case printer:
		d.Push()
		d.RotateAbout(-.09, 1000, 260)
		rect(841, 93, 302, 228, 5, ivory)
		for i := 0.; i < 5; i++ {
			slit(875, 130+i*27, 198-i*17)
		}
		rect(797, 205, 391, 174, 40, mint)
		rect(776, 245, 439, 198, 43, ivory)
		rect(812, 354, 363, 63, 18, ink)
		for _, x := range []float64{935, 1053} {
			line(x-23, 285, x+23, 301, 9, ink)
			line(x-23, 301, x+23, 285, 9, ink)
		}
		circle(1160, 297, 13, coral)
		for i := 0.; i < 6; i++ {
			shift := 14 * math.Sin(i*2)
			rect(818+shift, 529-i*14, 355, 42, 6, ivory)
		}
		d.MoveTo(848, 382)
		d.LineTo(1133, 382)
		d.CubicTo(1156, 440, 1109, 508, 1222, 523)
		d.LineTo(936, 523)
		d.CubicTo(824, 508, 868, 434, 848, 382)
		d.ClosePath()
		shape(ivory)
		for i := 0.; i < 4; i++ {
			slit(900+i*i*2, 412+i*23, 201-i*19)
		}
		d.Pop()
		for _, x := range []float64{773, 1218} {
			curve(x, 205, x+43, 159, x-29, 170, x+2, 113, 10, ivory)
		}
	case money:
		// Wings fold behind the note. Three small feathers escape below.
		d.Push()
		d.RotateAbout(-.23, 1000, 315)
		for _, v := range []float64{-1, 1} {
			d.Push()
			d.Translate(1000, 0)
			d.Scale(v, 1)
			d.MoveTo(72, 267)
			d.CubicTo(45, 203, 141, 188, 202, 103)
			d.CubicTo(251, 127, 203, 184, 189, 192)
			d.CubicTo(278, 155, 228, 242, 202, 243)
			d.CubicTo(265, 242, 230, 300, 132, 304)
			d.ClosePath()
			shape(ivory)
			d.Pop()
		}
		rect(793, 228, 414, 219, 18, mint)
		rect(815, 249, 370, 176, 12, "#CEEFBB")
		for _, x := range []float64{855, 1145} {
			for _, y := range []float64{286, 386} {
				circle(x, y, 17, mint)
			}
		}
		circle(1000, 337, 82, lemon)
		font(111, true)
		d.SetHexColor(ink)
		d.DrawStringAnchored("$", 1000, 330, .5, .5)
		d.Pop()
		for _, p := range [][3]float64{{764, 458, 77}, {833, 487, 58}, {898, 531, 46}} {
			line(p[0], p[1], p[0]-p[2]*.87, p[1]+p[2]*.5, 9, ivory)
		}
		d.Push()
		d.RotateAbout(.22, 1123, 513)
		d.MoveTo(1080, 531)
		d.CubicTo(1107, 489, 1152, 480, 1196, 493)
		d.CubicTo(1171, 534, 1125, 551, 1080, 531)
		d.ClosePath()
		shape(ivory)
		line(1061, 541, 1147, 510, 6, ink)
		d.Pop()
	case mouse:
		// A worried mouse and an enormous pointer, both attached to its cord.
		curve(943, 227, 785, 104, 734, 357, 922, 274, 14, ink)
		curve(922, 274, 1169, 164, 1005, 38, 905, 119, 14, ink)
		curve(905, 119, 852, 152, 1122, 221, 1014, 258, 14, ink)
		d.Push()
		d.RotateAbout(-.2, 974, 385)
		rect(853, 215, 242, 351, 116, mint)
		rect(836, 210, 242, 345, 113, ivory)
		line(956, 214, 956, 340, 7, ink)
		line(840, 340, 1074, 340, 7, ink)
		rect(931, 249, 50, 76, 24, coral)
		for i := 0.; i < 3; i++ {
			slit(944, 270+i*14, 24)
		}
		for _, x := range []float64{909, 1005} {
			d.DrawEllipse(x, 408, 25, 32)
			shape(ivory)
			dot(x+8, 399, 13, ink)
		}
		circle(957, 477, 14, ink)
		d.Pop()
		polygon(lemon, 1062, 142, 1240, 216, 1177, 240, 1223, 301, 1183, 331, 1137, 269, 1100, 328)
		for _, pair := range [][4]float64{{1042, 98, 1025, 63}, {1081, 112, 1094, 75}, {1019, 134, 979, 118}} {
			line(pair[0], pair[1], pair[2], pair[3], 8, ink)
		}
	}
}
