// Package pixelate 把图片转成像素风。
package pixelate

import (
	"cmp"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"

	_ "image/jpeg" // 注册 JPEG 解码器
)

// Decode 解码 PNG 或 JPEG。
func Decode(r io.Reader) (image.Image, error) {
	img, _, err := image.Decode(r)
	return img, err
}

// Encode 把 img 编码成 PNG 写到 w。
func Encode(w io.Writer, img image.Image) error {
	return png.Encode(w, img)
}

// MaxColors 返回颜色上限，levels 是每个通道的档数。
func MaxColors(levels int) int {
	return levels * levels * levels
}

// Apply 跑完整流程：Pixelate → Quantize → ScaleNearest，输出和原图一样大。
// block 是像素块边长，levels 见 MaxColors。
func Apply(img image.Image, block, levels int) *image.NRGBA {
	small := Pixelate(img, block)
	quant := Quantize(small, MaxColors(levels))
	return ScaleNearest(quant, img.Bounds().Dx(), img.Bounds().Dy())
}

// Pixelate 把图按 block×block 分块，每块取平均色，得到一张小图。
// 透明像素先叠到白底上再算，不然透明区会发黑。
func Pixelate(img image.Image, block int) *image.NRGBA {
	if block < 1 {
		block = 1
	}
	b := img.Bounds()
	w := (b.Dx() + block - 1) / block // 向上取整，边角上不足一块的也算一块
	h := (b.Dy() + block - 1) / block
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	for sy := 0; sy < h; sy++ {
		y0 := b.Min.Y + sy*block
		y1 := min(y0+block, b.Max.Y)
		for sx := 0; sx < w; sx++ {
			x0 := b.Min.X + sx*block
			x1 := min(x0+block, b.Max.X)

			// RGBA() 返回预乘过的 16 位颜色，加上 (0xffff - a) 就是叠到白底上
			var sr, sg, sb int
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r, g, bl, a := rgbaAt(img, x, y)
					sr += int((r + 0xffff - a) >> 8)
					sg += int((g + 0xffff - a) >> 8)
					sb += int((bl + 0xffff - a) >> 8)
				}
			}
			n := (x1 - x0) * (y1 - y0)
			out.SetNRGBA(sx, sy, color.NRGBA{
				R: uint8((sr + n/2) / n),
				G: uint8((sg + n/2) / n),
				B: uint8((sb + n/2) / n),
				A: 255,
			})
		}
	}
	return out
}

type colorCount struct {
	c color.NRGBA
	n int // 这个颜色出现的次数
}

// box 是一组颜色。切开后内容不会再变，所以各通道的 min/max 算一次存下来就够。
type box struct {
	pts    []colorCount
	lo, hi [3]uint8
}

func newBox(pts []colorCount) box {
	b := box{pts: pts, lo: [3]uint8{255, 255, 255}}
	for _, p := range pts {
		for i := 0; i < 3; i++ {
			v := channel(p.c, i)
			if v < b.lo[i] {
				b.lo[i] = v
			}
			if v > b.hi[i] {
				b.hi[i] = v
			}
		}
	}
	return b
}

func channel(c color.NRGBA, i int) uint8 {
	switch i {
	case 0:
		return c.R
	case 1:
		return c.G
	default:
		return c.B
	}
}

func colorKey(c color.NRGBA) uint32 {
	return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

func colorFromKey(key uint32) color.NRGBA {
	return color.NRGBA{R: uint8(key >> 16), G: uint8(key >> 8), B: uint8(key), A: 255}
}

func (b box) rangeOf(ch int) int {
	return int(b.hi[ch]) - int(b.lo[ch])
}

// score 用来挑下一个要切的 box，跨度大、颜色多的先切。
func (b box) score() int {
	r := b.rangeOf(0)
	if g := b.rangeOf(1); g > r {
		r = g
	}
	if bl := b.rangeOf(2); bl > r {
		r = bl
	}
	return r * len(b.pts)
}

// splitBox 沿跨度最大的通道切，切在像素数的中位数上。
func splitBox(b box) (box, box) {
	ch, best := 0, -1
	for i := 0; i < 3; i++ {
		if r := b.rangeOf(i); r > best {
			best, ch = r, i
		}
	}
	// 通道值相同的再按完整颜色比一遍，不然排序结果不固定
	slices.SortFunc(b.pts, func(p, q colorCount) int {
		if d := int(channel(p.c, ch)) - int(channel(q.c, ch)); d != 0 {
			return d
		}
		return cmp.Compare(colorKey(p.c), colorKey(q.c))
	})

	total := 0
	for _, p := range b.pts {
		total += p.n
	}
	half, sum, mid := total/2, 0, 1
	for i, p := range b.pts {
		sum += p.n
		if sum >= half {
			mid = i + 1
			break
		}
	}
	if mid < 1 {
		mid = 1
	}
	if mid > len(b.pts)-1 {
		mid = len(b.pts) - 1
	}
	return newBox(b.pts[:mid]), newBox(b.pts[mid:])
}

func dist2(a, b color.NRGBA) int {
	dr := int(a.R) - int(b.R)
	dg := int(a.G) - int(b.G)
	db := int(a.B) - int(b.B)
	return dr*dr + dg*dg + db*db
}

// nearest 找调色板里离 c 最近的颜色。
func nearest(palette []color.NRGBA, c color.NRGBA) color.NRGBA {
	best, bestD := palette[0], dist2(c, palette[0])
	for _, p := range palette[1:] {
		if d := dist2(c, p); d < bestD {
			best, bestD = p, d
		}
	}
	return best
}

// Quantize 用 median cut 把图里的颜色压到 maxColors 种以内。
// 同一张图每次的结果都一样。
func Quantize(img *image.NRGBA, maxColors int) *image.NRGBA {
	if maxColors < 2 {
		maxColors = 2
	}
	b := img.Bounds()

	// 统计每种颜色出现的次数
	hist := make(map[uint32]int)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			hist[colorKey(img.NRGBAAt(x, y))]++
		}
	}
	if len(hist) == 0 {
		return image.NewNRGBA(b)
	}

	points := make([]colorCount, 0, len(hist))
	for key, n := range hist {
		points = append(points, colorCount{c: colorFromKey(key), n: n})
	}
	// map 的遍历顺序是随机的，先排一下
	slices.SortFunc(points, func(p, q colorCount) int {
		return cmp.Compare(colorKey(p.c), colorKey(q.c))
	})

	// 反复对半切，直到切够 maxColors 份，或者每份都只剩一种颜色
	boxes := []box{newBox(points)}
	for len(boxes) < maxColors {
		idx, best := -1, -1
		for i := range boxes {
			if len(boxes[i].pts) < 2 {
				continue
			}
			if s := boxes[i].score(); s > best {
				best, idx = s, i
			}
		}
		if idx < 0 {
			break
		}
		a, c := splitBox(boxes[idx])
		boxes = append(boxes[:idx], boxes[idx+1:]...)
		boxes = append(boxes, a, c)
	}

	// 每份取加权平均色，组成调色板
	palette := make([]color.NRGBA, 0, len(boxes))
	for _, bx := range boxes {
		var sr, sg, sb, total int
		for _, p := range bx.pts {
			sr += int(p.c.R) * p.n
			sg += int(p.c.G) * p.n
			sb += int(p.c.B) * p.n
			total += p.n
		}
		palette = append(palette, color.NRGBA{
			R: uint8((sr + total/2) / total),
			G: uint8((sg + total/2) / total),
			B: uint8((sb + total/2) / total),
			A: 255,
		})
	}

	// 每种颜色只找一次最近色，记到表里
	mapping := make(map[uint32]color.NRGBA, len(hist))
	for _, bx := range boxes {
		for _, p := range bx.pts {
			mapping[colorKey(p.c)] = nearest(palette, p.c)
		}
	}

	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.SetNRGBA(x, y, mapping[colorKey(img.NRGBAAt(x, y))])
		}
	}
	return out
}

// ScaleNearest 把图放大到 w×h，直接取最近的源像素，不做插值。
func ScaleNearest(img image.Image, w, h int) *image.NRGBA {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	src := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := src.Min.Y + y*src.Dy()/h
		for x := 0; x < w; x++ {
			sx := src.Min.X + x*src.Dx()/w
			out.SetNRGBA(x, y, nrgbaAt(img, sx, sy))
		}
	}
	return out
}

// UniqueColors 数一下图里一共用了多少种颜色，不看透明度。
func UniqueColors(img image.Image) int {
	b := img.Bounds()
	seen := make(map[uint32]struct{})
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			seen[colorKey(nrgbaAt(img, x, y))] = struct{}{}
		}
	}
	return len(seen)
}

// NRGBA 和 YCbCr（JPEG 解码出来的就是它）直接读，比走 At() 快。
func rgbaAt(img image.Image, x, y int) (r, g, b, a uint32) {
	switch src := img.(type) {
	case *image.NRGBA:
		return src.NRGBAAt(x, y).RGBA()
	case *image.YCbCr:
		return src.YCbCrAt(x, y).RGBA()
	default:
		return img.At(x, y).RGBA()
	}
}

func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	if src, ok := img.(*image.NRGBA); ok {
		return src.NRGBAAt(x, y)
	}
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}
