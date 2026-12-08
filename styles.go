package pixelate

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// Options 是 Apply 的参数。
type Options struct {
	Style   string // 风格，见 Styles；空字符串按 "pixel"
	Variant string // 风格的附加选项，比如掌机的配色
	Block   int    // 像素块边长，小于 1 时用风格的默认值
	Levels  int    // 每通道档数，小于 2 时用风格的默认值
}

// Variant 是风格的一个附加选项。
type Variant struct {
	ID   string
	Name string
}

// StyleInfo 是一种风格的说明和默认参数。
type StyleInfo struct {
	ID             string
	Name           string
	Blurb          string
	DefaultBlock   int
	DefaultLevels  int // 0 表示这个风格不看档数
	Variants       []Variant
	DefaultVariant string
}

// Styles 是全部风格，顺序就是网页和命令行帮助里的顺序。
var Styles = []StyleInfo{
	{ID: "pixel", Name: "经典像素", Blurb: "块平均加量化", DefaultBlock: 8, DefaultLevels: 16},
	{ID: "handheld", Name: "掌机绿屏", Blurb: "4 色液晶屏", DefaultBlock: 6,
		Variants: []Variant{
			{ID: "green", Name: "绿屏"},
			{ID: "gray", Name: "黑白"},
			{ID: "amber", Name: "琥珀"},
			{ID: "blue", Name: "海蓝"},
		}, DefaultVariant: "green"},
	{ID: "console", Name: "8-bit 主机", Blurb: "固定 16 色", DefaultBlock: 8},
	{ID: "dither", Name: "抖动", Blurb: "Bayer 有序抖动", DefaultBlock: 4, DefaultLevels: 4},
	{ID: "outline", Name: "描边", Blurb: "色块加描边", DefaultBlock: 8, DefaultLevels: 4},
	{ID: "led", Name: "点阵灯", Blurb: "发光圆点灯珠", DefaultBlock: 10, DefaultLevels: 4},
	{ID: "crt", Name: "显像管", Blurb: "扫描线和暗角", DefaultBlock: 6, DefaultLevels: 8},
}

// Resolve 把 o 里的默认值补齐。风格或配色不合法时返回 error。
func Resolve(o Options) (Options, error) {
	if o.Style == "" {
		o.Style = Styles[0].ID
	}
	st, ok := FindStyle(o.Style)
	if !ok {
		return o, fmt.Errorf("没有 %q 这种风格", o.Style)
	}
	if o.Block < 1 {
		o.Block = st.DefaultBlock
	}
	if st.DefaultLevels == 0 {
		o.Levels = 0
	} else if o.Levels < 2 {
		o.Levels = st.DefaultLevels
	}
	switch {
	case len(st.Variants) == 0:
		if o.Variant != "" {
			return o, fmt.Errorf("%s 没有配色可选", st.Name)
		}
	case o.Variant == "":
		o.Variant = st.DefaultVariant
	default:
		found := false
		for _, v := range st.Variants {
			if v.ID == o.Variant {
				found = true
			}
		}
		if !found {
			return o, fmt.Errorf("%s 没有叫 %q 的配色", st.Name, o.Variant)
		}
	}
	return o, nil
}

// FindStyle 按 ID 找风格。
func FindStyle(id string) (StyleInfo, bool) {
	for _, st := range Styles {
		if st.ID == id {
			return st, true
		}
	}
	return StyleInfo{}, false
}

// Apply 按风格处理整张图，输出和原图一样大。
func Apply(img image.Image, o Options) (*image.NRGBA, error) {
	o, err := Resolve(o)
	if err != nil {
		return nil, err
	}
	return styleFuncs[o.Style](img, o), nil
}

// ColorCap 返回这组参数下最多会出现多少种颜色，参数不合法时返回 0。
func ColorCap(o Options) int {
	o, err := Resolve(o)
	if err != nil {
		return 0
	}
	switch o.Style {
	case "handheld":
		return len(handheldPalettes[o.Variant])
	case "console":
		return len(consolePalette)
	default:
		return MaxColors(o.Levels)
	}
}

var styleFuncs = map[string]func(src image.Image, o Options) *image.NRGBA{
	"pixel":    stylePixel,
	"handheld": styleHandheld,
	"console":  styleConsole,
	"dither":   styleDither,
	"outline":  styleOutline,
	"led":      styleLED,
	"crt":      styleCRT,
}

func stylePixel(src image.Image, o Options) *image.NRGBA {
	small := Pixelate(src, o.Block)
	quant := Quantize(small, MaxColors(o.Levels))
	return ScaleNearest(quant, src.Bounds().Dx(), src.Bounds().Dy())
}

// 液晶屏的配色，从最暗到最亮。
var handheldPalettes = map[string][]color.NRGBA{
	"green": hexList("#0f380f", "#306230", "#8bac0f", "#9bbc0f"),
	"gray":  hexList("#1a1a1a", "#5a5a5a", "#a8a8a8", "#e0e0e0"),
	"amber": hexList("#2e1a00", "#8a5200", "#d99a3c", "#ffe6b3"),
	"blue":  hexList("#0f2d4a", "#2a6a8a", "#6fb8d8", "#d8f4ff"),
}

func styleHandheld(src image.Image, o Options) *image.NRGBA {
	pal := handheldPalettes[o.Variant]
	last := len(pal) - 1
	small := Pixelate(src, o.Block)
	for y := 0; y < small.Bounds().Dy(); y++ {
		for x := 0; x < small.Bounds().Dx(); x++ {
			v := luma(small.NRGBAAt(x, y))*float64(last) + bayer4[y&3][x&3] - 0.5
			small.SetNRGBA(x, y, pal[clampInt(int(math.Round(v)), 0, last)])
		}
	}
	out := ScaleNearest(small, src.Bounds().Dx(), src.Bounds().Dy())
	drawGrid(out, o.Block, pal[0])
	return out
}

// drawGrid 在色块之间画细线，像液晶屏的点阵。
func drawGrid(out *image.NRGBA, block int, c color.NRGBA) {
	if block < 3 {
		return
	}
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	sw, sh := ceilDiv(w, block), ceilDiv(h, block)
	line := color.NRGBA{R: c.R, G: c.G, B: c.B, A: 70}
	t := 1
	if block >= 10 {
		t = 2
	}
	for sx := 1; sx < sw; sx++ {
		x := ceilDiv(sx*w, sw)
		fillRect(out, x, 0, t, h, line)
	}
	for sy := 1; sy < sh; sy++ {
		y := ceilDiv(sy*h, sh)
		fillRect(out, 0, y, w, t, line)
	}
}

// 一套复古主机味道的 16 色：四个灰阶加十二个颜色。
var consolePalette = hexList(
	"#10121c", "#3b4261", "#8b93a7", "#f2f0e6",
	"#8e2b3c", "#e5484d", "#f08a3c", "#f7d154",
	"#86d45c", "#2f9e5b", "#3fb8c9", "#2d4fa3",
	"#4f8df0", "#8a5bd6", "#e070b8", "#9a6b45",
)

// consoleJitter 是选色前加的抖动幅度，过渡的地方会出现零星的点，不至于整片死平。
const consoleJitter = 44

func styleConsole(src image.Image, o Options) *image.NRGBA {
	small := Pixelate(src, o.Block)
	for y := 0; y < small.Bounds().Dy(); y++ {
		for x := 0; x < small.Bounds().Dx(); x++ {
			c := small.NRGBAAt(x, y)
			t := (bayer8[y&7][x&7] - 0.5) * consoleJitter
			small.SetNRGBA(x, y, nearestColor(consolePalette, color.NRGBA{
				R: jitter(c.R, t),
				G: jitter(c.G, t),
				B: jitter(c.B, t),
				A: 255,
			}))
		}
	}
	return ScaleNearest(small, src.Bounds().Dx(), src.Bounds().Dy())
}

// jitter 把 v 加上 d，结果限制在 0 到 255。
func jitter(v uint8, d float64) uint8 {
	return uint8(clampF(math.Round(float64(v)+d), 0, 255))
}

func styleDither(src image.Image, o Options) *image.NRGBA {
	small := Pixelate(src, o.Block)
	last := float64(o.Levels - 1)
	for y := 0; y < small.Bounds().Dy(); y++ {
		for x := 0; x < small.Bounds().Dx(); x++ {
			small.SetNRGBA(x, y, ditherColor(small.NRGBAAt(x, y), last, bayer8[y&7][x&7]))
		}
	}
	return ScaleNearest(small, src.Bounds().Dx(), src.Bounds().Dy())
}

// ditherColor 把 c 压到每通道 last+1 档的网格上：先取最近的格点，再按余差的大小，
// 借助 threshold 决定要不要换成余差方向上的那个相邻格点。每个格子只在两种相近的颜色里选，
// 抖出来的纹理是规整的，不会每个通道各跳各的变成彩点。threshold 在 0 到 1 之间。
func ditherColor(c color.NRGBA, last, threshold float64) color.NRGBA {
	v := [3]float64{float64(c.R) / 255 * last, float64(c.G) / 255 * last, float64(c.B) / 255 * last}
	var near, dir [3]int // 最近的格点；朝余差方向走一步的方向
	for i := range v {
		near[i] = clampInt(int(math.Round(v[i])), 0, int(last))
		switch {
		case v[i] > float64(near[i]):
			dir[i] = 1
		case v[i] < float64(near[i]):
			dir[i] = -1
		}
	}
	var along, length float64
	for i := range v {
		along += (v[i] - float64(near[i])) * float64(dir[i])
		length += float64(dir[i] * dir[i])
	}
	share := 0.0 // 相邻格点应该占的比例，这样两种颜色混起来平均正好是原来的颜色
	if length > 0 {
		share = clampF(along/length, 0, 1)
	}
	if threshold < share {
		for i := range near {
			near[i] = clampInt(near[i]+dir[i], 0, int(last))
		}
	}
	return color.NRGBA{
		R: uint8(math.Round(float64(near[0]) / last * 255)),
		G: uint8(math.Round(float64(near[1]) / last * 255)),
		B: uint8(math.Round(float64(near[2]) / last * 255)),
		A: 255,
	}
}

var ink = color.NRGBA{R: 0x12, G: 0x12, B: 0x1c, A: 255}

// 两个颜色差到这个程度就算一条边。
const edgeDist = 20000

func styleOutline(src image.Image, o Options) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	small := Pixelate(src, o.Block)
	saturate(small, 1.3)
	quant := Quantize(small, MaxColors(o.Levels))
	out := ScaleNearest(quant, w, h)

	sw, sh := quant.Bounds().Dx(), quant.Bounds().Dy()
	lw := max(1, o.Block/4)
	for sy := 0; sy < sh; sy++ {
		y0, y1 := ceilDiv(sy*h, sh), ceilDiv((sy+1)*h, sh)
		for sx := 0; sx < sw; sx++ {
			x0, x1 := ceilDiv(sx*w, sw), ceilDiv((sx+1)*w, sw)
			c := quant.NRGBAAt(sx, sy)
			if sx+1 < sw && colorDist(c, quant.NRGBAAt(sx+1, sy)) > edgeDist {
				fillRect(out, x1-lw/2, y0, lw, y1-y0, ink)
			}
			if sy+1 < sh && colorDist(c, quant.NRGBAAt(sx, sy+1)) > edgeDist {
				fillRect(out, x0, y1-lw/2, x1-x0, lw, ink)
			}
		}
	}
	// 外面一圈也描上
	fillRect(out, 0, 0, w, lw, ink)
	fillRect(out, 0, h-lw, w, lw, ink)
	fillRect(out, 0, 0, lw, h, ink)
	fillRect(out, w-lw, 0, lw, h, ink)
	return out
}

// saturate 把每个通道推离它自己的亮度，k 大于 1 时颜色更鲜艳。
func saturate(img *image.NRGBA, k float64) {
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := img.NRGBAAt(x, y)
			l := luma(c) * 255
			img.SetNRGBA(x, y, color.NRGBA{
				R: push(c.R, l, k),
				G: push(c.G, l, k),
				B: push(c.B, l, k),
				A: 255,
			})
		}
	}
}

func push(v uint8, l, k float64) uint8 {
	return uint8(clampF(math.Round(l+(float64(v)-l)*k), 0, 255))
}

var ledOff = color.NRGBA{R: 0x0b, G: 0x0d, B: 0x12, A: 255}

func styleLED(src image.Image, o Options) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	small := Pixelate(src, o.Block)
	saturate(small, 1.5)
	quant := Quantize(small, MaxColors(o.Levels))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = ledOff.R, ledOff.G, ledOff.B, 255
	}

	sw, sh := quant.Bounds().Dx(), quant.Bounds().Dy()
	for sy := 0; sy < sh; sy++ {
		y0, y1 := ceilDiv(sy*h, sh), ceilDiv((sy+1)*h, sh)
		for sx := 0; sx < sw; sx++ {
			x0, x1 := ceilDiv(sx*w, sw), ceilDiv((sx+1)*w, sw)
			c := quant.NRGBAAt(sx, sy)
			l := luma(c)
			// 全黑的格子灯是灭的，只留一个看得出灯板的暗点
			if l < 0.08 {
				c = color.NRGBA{R: 0x1a, G: 0x1d, B: 0x25, A: 255}
			}
			r := float64(min(x1-x0, y1-y0)) * 0.42
			glowR := r * 1.6 // 微光到这么远为止，刚好照不到格子的四个角
			cx, cy := float64(x0)+float64(x1-x0)/2, float64(y0)+float64(y1-y0)/2
			glow := 0.3 * l
			for y := max(y0-1, 0); y < min(y1+1, h); y++ {
				dy := float64(y) + 0.5 - cy
				for x := max(x0-1, 0); x < min(x1+1, w); x++ {
					dx := float64(x) + 0.5 - cx
					d2 := dx*dx + dy*dy
					if d2 > (r+0.5)*(r+0.5) && d2 > glowR*glowR {
						continue
					}
					d := math.Sqrt(d2)
					a := clampF(r+0.5-d, 0, 1)
					if glow > 0 {
						a = math.Max(a, glow*clampF((glowR-d)/(r*0.9), 0, 1))
					}
					if a > 0 {
						blendPixel(out, x, y, c, a)
					}
				}
			}
		}
	}
	return out
}

func styleCRT(src image.Image, o Options) *image.NRGBA {
	base := stylePixel(src, o)
	w, h := base.Bounds().Dx(), base.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == 0 || h == 0 {
		return out
	}
	sh := ceilDiv(h, o.Block)
	for y := 0; y < h; y++ {
		// 每一行色块的下 40% 压暗，就是扫描线
		scan := 1.0
		if o.Block >= 3 {
			sy := y * sh / h
			y0, y1 := ceilDiv(sy*h, sh), ceilDiv((sy+1)*h, sh)
			if float64(y-y0) >= float64(y1-y0)*0.4 {
				scan = 0.72
			}
		} else if o.Block == 2 && y%2 == 1 {
			scan = 0.8
		}
		ny := (float64(y)+0.5)/float64(h)*2 - 1
		for x := 0; x < w; x++ {
			// 溢光：自己占大头，再借一点上下左右的颜色
			var sr, sg, sb int
			for _, p := range [][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				i := base.PixOffset(min(max(p[0], 0), w-1), min(max(p[1], 0), h-1))
				sr += int(base.Pix[i])
				sg += int(base.Pix[i+1])
				sb += int(base.Pix[i+2])
			}
			i := base.PixOffset(x, y)
			r := (int(base.Pix[i])*3 + sr/4) / 4
			g := (int(base.Pix[i+1])*3 + sg/4) / 4
			b := (int(base.Pix[i+2])*3 + sb/4) / 4

			nx := (float64(x)+0.5)/float64(w)*2 - 1
			vig := 1 - 0.30*math.Pow(clampF((nx*nx+ny*ny)/2, 0, 1), 1.2)
			m := scan * vig
			j := out.PixOffset(x, y)
			out.Pix[j] = uint8(clampF(math.Round(float64(r)*m), 0, 255))
			out.Pix[j+1] = uint8(clampF(math.Round(float64(g)*m), 0, 255))
			out.Pix[j+2] = uint8(clampF(math.Round(float64(b)*m), 0, 255))
			out.Pix[j+3] = 255
		}
	}
	return out
}

// bayer4 和 bayer8 是 Bayer 阈值表，每个值在 0 到 1 之间，铺得越开抖出来越细。
var (
	bayer4 = buildBayer(4)
	bayer8 = buildBayer(8)
)

func buildBayer(n int) [][]float64 {
	m := [][]float64{{0, 2}, {3, 1}}
	for size := 2; size < n; size *= 2 {
		next := make([][]float64, size*2)
		for y := 0; y < size*2; y++ {
			next[y] = make([]float64, size*2)
		}
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				v := m[y][x] * 4
				next[y][x] = v
				next[y][x+size] = v + 2
				next[y+size][x] = v + 3
				next[y+size][x+size] = v + 1
			}
		}
		m = next
	}
	for y := range m {
		for x := range m[y] {
			m[y][x] /= float64(n * n)
		}
	}
	return m
}

// colorDist 是两个颜色看起来的差距，人眼对绿色最敏感、蓝色最不敏感，所以加权不一样。
func colorDist(a, b color.NRGBA) float64 {
	rm := (float64(a.R) + float64(b.R)) / 2
	dr := float64(a.R) - float64(b.R)
	dg := float64(a.G) - float64(b.G)
	db := float64(a.B) - float64(b.B)
	return (2+rm/256)*dr*dr + 4*dg*dg + (2+(255-rm)/256)*db*db
}

// nearestColor 在固定调色板里找看起来最接近 c 的颜色。
func nearestColor(pal []color.NRGBA, c color.NRGBA) color.NRGBA {
	best, bestD := pal[0], math.Inf(1)
	for _, p := range pal {
		if d := colorDist(c, p); d < bestD {
			best, bestD = p, d
		}
	}
	return best
}

// luma 是 0 到 1 之间的亮度。
func luma(c color.NRGBA) float64 {
	return (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
}

// fillRect 用 c 填一块区域，半透明的 c 会和底下的颜色混合，越界的部分自动裁掉。
func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	x0, y0 := max(x, 0), max(y, 0)
	x1, y1 := min(x+w, img.Bounds().Dx()), min(y+h, img.Bounds().Dy())
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			blendPixel(img, xx, yy, c, float64(c.A)/255)
		}
	}
}

// blendPixel 把 c 按 a 的比例盖到 (x, y) 上。
func blendPixel(img *image.NRGBA, x, y int, c color.NRGBA, a float64) {
	i := img.PixOffset(x, y)
	img.Pix[i] = uint8(float64(c.R)*a + float64(img.Pix[i])*(1-a) + 0.5)
	img.Pix[i+1] = uint8(float64(c.G)*a + float64(img.Pix[i+1])*(1-a) + 0.5)
	img.Pix[i+2] = uint8(float64(c.B)*a + float64(img.Pix[i+2])*(1-a) + 0.5)
	img.Pix[i+3] = 255
}

// ceilDiv 是 a / b 向上取整。
func ceilDiv(a, b int) int {
	return (a + b - 1) / b
}

func clampInt(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func clampF(v, lo, hi float64) float64 {
	return math.Min(math.Max(v, lo), hi)
}

func hexList(ss ...string) []color.NRGBA {
	out := make([]color.NRGBA, len(ss))
	for i, s := range ss {
		var v uint32
		fmt.Sscanf(s, "#%06x", &v)
		out[i] = color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
	}
	return out
}
