package pixelate

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"slices"
	"testing"
)

func rgb(r, g, b uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func sameImage(a, b *image.NRGBA) bool {
	return a.Bounds() == b.Bounds() && a.Stride == b.Stride && bytes.Equal(a.Pix, b.Pix)
}

// pixel 读一个像素，越界时直接让测试失败。
func pixel(t *testing.T, img image.Image, x, y int) color.NRGBA {
	t.Helper()
	if !image.Pt(x, y).In(img.Bounds()) {
		t.Fatalf("读取越界像素 (%d,%d)，图片范围 %v", x, y, img.Bounds())
	}
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// genericImg 包一层，让代码认不出里面是什么类型，只能走 At()。
type genericImg struct{ image.Image }

// randImage 造一张随机图，通道取值限制在 [0, span) 内。span 越小重复颜色越多。
func randImage(rng *rand.Rand, w, h, span int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i+0] = uint8(rng.Intn(span))
		m.Pix[i+1] = uint8(rng.Intn(span))
		m.Pix[i+2] = uint8(rng.Intn(span))
		m.Pix[i+3] = 255
	}
	return m
}

func TestMaxColors(t *testing.T) {
	for levels, want := range map[int]int{2: 8, 4: 64, 16: 4096} {
		if got := MaxColors(levels); got != want {
			t.Errorf("MaxColors(%d) = %d, want %d", levels, got, want)
		}
	}
}

func TestPixelate(t *testing.T) {
	t.Run("纯色", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 6, 4))
		for y := 0; y < 4; y++ {
			for x := 0; x < 6; x++ {
				src.SetNRGBA(x, y, rgb(10, 20, 30))
			}
		}
		got := Pixelate(src, 2)
		if want := image.Rect(0, 0, 3, 2); got.Bounds() != want {
			t.Fatalf("小图尺寸 = %v, want %v", got.Bounds(), want)
		}
		for y := 0; y < 2; y++ {
			for x := 0; x < 3; x++ {
				if c := pixel(t, got, x, y); c != rgb(10, 20, 30) {
					t.Errorf("块 (%d,%d) = %v, want %v", x, y, c, rgb(10, 20, 30))
				}
			}
		}
	})

	// 5×3 的图按 2 切，右边和下边的块只有 1 像素宽，平均值是手算的
	t.Run("边缘块", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 5, 3))
		for y := 0; y < 3; y++ {
			for x := 0; x < 5; x++ {
				src.SetNRGBA(x, y, rgb(uint8(4*x+y), uint8(20*y+1), 100))
			}
		}
		want := [][]color.NRGBA{
			{rgb(3, 11, 100), rgb(11, 11, 100), rgb(17, 11, 100)},
			{rgb(4, 41, 100), rgb(12, 41, 100), rgb(18, 41, 100)},
		}
		got := Pixelate(src, 2)
		if wantRect := image.Rect(0, 0, 3, 2); got.Bounds() != wantRect {
			t.Fatalf("小图尺寸 = %v, want %v", got.Bounds(), wantRect)
		}
		for y, row := range want {
			for x, w := range row {
				if c := pixel(t, got, x, y); c != w {
					t.Errorf("块 (%d,%d) = %v, want %v", x, y, c, w)
				}
			}
		}
	})

	// 一个块里四个像素：全透明、黑、半透明红、白。半透明红叠到白底上是 (255,127,127)，
	// 四个平均下来是 (191,159,159)。
	t.Run("透明区叠到白底", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		src.SetNRGBA(0, 0, color.NRGBA{A: 0})
		src.SetNRGBA(1, 0, rgb(0, 0, 0))
		src.SetNRGBA(0, 1, color.NRGBA{R: 255, A: 128})
		src.SetNRGBA(1, 1, rgb(255, 255, 255))

		if c := pixel(t, Pixelate(src, 2), 0, 0); c != rgb(191, 159, 159) {
			t.Errorf("平均色 = %v, want (191,159,159)", c)
		}

		got := Pixelate(image.NewNRGBA(image.Rect(0, 0, 3, 3)), 3)
		if c := pixel(t, got, 0, 0); c != rgb(255, 255, 255) {
			t.Errorf("全透明图的平均色 = %v, want 白色", c)
		}
	})

	t.Run("block 小于 1", func(t *testing.T) {
		src := randImage(rand.New(rand.NewSource(1)), 3, 2, 256)
		for _, block := range []int{0, -5} {
			if got := Pixelate(src, block); !sameImage(got, src) {
				t.Errorf("Pixelate(block=%d) 应当等于原图", block)
			}
		}
	})

	t.Run("block 比图大", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
		for y := 0; y < 2; y++ {
			for x := 0; x < 3; x++ {
				src.SetNRGBA(x, y, rgb(uint8(x), uint8(y), 7))
			}
		}
		got := Pixelate(src, 10)
		if want := image.Rect(0, 0, 1, 1); got.Bounds() != want {
			t.Fatalf("小图尺寸 = %v, want %v", got.Bounds(), want)
		}
		if c := pixel(t, got, 0, 0); c != rgb(1, 1, 7) {
			t.Errorf("平均色 = %v, want (1,1,7)", c)
		}
	})

	t.Run("子图", func(t *testing.T) {
		// 把 5×3 放到一张 12×12 白图的 (3,5) 处
		big := image.NewNRGBA(image.Rect(0, 0, 12, 12))
		for i := 0; i < len(big.Pix); i += 4 {
			big.Pix[i], big.Pix[i+1], big.Pix[i+2], big.Pix[i+3] = 255, 255, 255, 255
		}
		for y := 0; y < 3; y++ {
			for x := 0; x < 5; x++ {
				big.SetNRGBA(3+x, 5+y, rgb(uint8(4*x+y), uint8(20*y+1), 100))
			}
		}
		sub := big.SubImage(image.Rect(3, 5, 8, 8)).(*image.NRGBA)
		got := Pixelate(sub, 2)
		if c := pixel(t, got, 0, 0); c != rgb(3, 11, 100) {
			t.Errorf("子图左上块 = %v, want (3,11,100)", c)
		}
		if c := pixel(t, got, 2, 1); c != rgb(18, 41, 100) {
			t.Errorf("子图右下块 = %v, want (18,41,100)", c)
		}
		if c := pixel(t, Pixelate(big, 2), 0, 0); c != rgb(255, 255, 255) {
			t.Errorf("大图左上块 = %v, want 白色", c)
		}
	})

	t.Run("NRGBA 和 YCbCr", func(t *testing.T) {
		rng := rand.New(rand.NewSource(7))
		nrgba := randImage(rng, 9, 7, 256)
		ycbcr := image.NewYCbCr(image.Rect(0, 0, 9, 7), image.YCbCrSubsampleRatio420)
		for i := range ycbcr.Y {
			ycbcr.Y[i] = uint8(rng.Intn(256))
		}
		for i := range ycbcr.Cb {
			ycbcr.Cb[i] = uint8(rng.Intn(256))
			ycbcr.Cr[i] = uint8(rng.Intn(256))
		}
		for _, img := range []image.Image{nrgba, ycbcr} {
			if !sameImage(Pixelate(img, 2), Pixelate(genericImg{img}, 2)) {
				t.Errorf("%T: 直接读和走 At() 的结果不一致", img)
			}
		}
	})
}

func TestQuantize(t *testing.T) {
	t.Run("颜色数没超上限时不变", func(t *testing.T) {
		colors := []color.NRGBA{rgb(0, 0, 0), rgb(255, 255, 255), rgb(255, 0, 0), rgb(0, 0, 255), rgb(0, 255, 0)}
		src := image.NewNRGBA(image.Rect(0, 0, len(colors), 2))
		for y := 0; y < 2; y++ {
			for x, c := range colors {
				src.SetNRGBA(x, y, c)
			}
		}
		for _, maxColors := range []int{len(colors), 64, 4096} {
			if got := Quantize(src, maxColors); !sameImage(got, src) {
				t.Errorf("Quantize(maxColors=%d) 应当等于原图", maxColors)
			}
		}
	})

	t.Run("颜色数压到上限以内", func(t *testing.T) {
		src := randImage(rand.New(rand.NewSource(2)), 24, 16, 256)
		for _, maxColors := range []int{2, 8, 64} {
			got := Quantize(src, maxColors)
			if n := UniqueColors(got); n > maxColors || n < 1 {
				t.Errorf("maxColors=%d: 输出用了 %d 种颜色", maxColors, n)
			}
			if c := pixel(t, got, 5, 5); c.A != 255 {
				t.Errorf("maxColors=%d: 输出有半透明像素 %v", maxColors, c)
			}
		}
	})

	t.Run("上限小于 2", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
		src.SetNRGBA(0, 0, rgb(10, 20, 30))
		src.SetNRGBA(1, 0, rgb(200, 100, 50))
		src.SetNRGBA(2, 0, rgb(10, 20, 30))
		src.SetNRGBA(3, 0, rgb(200, 100, 50))
		for _, maxColors := range []int{-3, 0, 1} {
			if got := Quantize(src, maxColors); !sameImage(got, src) {
				t.Errorf("Quantize(maxColors=%d) 应当等于原图", maxColors)
			}
		}
	})

	t.Run("空图", func(t *testing.T) {
		empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
		if got := Quantize(empty, 8); !sameImage(got, empty) {
			t.Errorf("空图应当返回空图")
		}
	})

	t.Run("子图", func(t *testing.T) {
		big := randImage(rand.New(rand.NewSource(3)), 20, 20, 256)
		sub := big.SubImage(image.Rect(2, 3, 15, 11)).(*image.NRGBA) // 13×8
		got := Quantize(sub, 16)
		if got.Bounds() != sub.Bounds() {
			t.Fatalf("输出范围 = %v, want %v", got.Bounds(), sub.Bounds())
		}
		// 把子图拷到原点处再算，结果应该一样
		copied := image.NewNRGBA(image.Rect(0, 0, 13, 8))
		for y := 0; y < 8; y++ {
			for x := 0; x < 13; x++ {
				copied.SetNRGBA(x, y, sub.NRGBAAt(x+2, y+3))
			}
		}
		want := Quantize(copied, 16)
		for y := 0; y < 8; y++ {
			for x := 0; x < 13; x++ {
				if a, b := pixel(t, got, x+2, y+3), pixel(t, want, x, y); a != b {
					t.Fatalf("子图 (%d,%d) = %v, want %v", x+2, y+3, a, b)
				}
			}
		}
	})

	t.Run("每次结果相同", func(t *testing.T) {
		src := randImage(rand.New(rand.NewSource(4)), 40, 24, 32)
		first := Quantize(src, 12)
		for i := 0; i < 5; i++ {
			if again := Quantize(src, 12); !sameImage(again, first) {
				t.Fatalf("第 %d 次的结果和第一次不一样", i+2)
			}
		}
	})
}

// naiveQuantize 是 quantize 最直接的写法，什么都没缓存。
// Quantize 的结果必须和它逐像素相同。
func TestQuantizeSameAsNaive(t *testing.T) {
	rng := rand.New(rand.NewSource(20241205))
	cases := []struct {
		w, h, span int
	}{
		{16, 16, 4}, // 颜色很少
		{32, 24, 16},
		{48, 32, 256}, // 几乎没有重复颜色
		{1, 9, 8},
		{7, 1, 3},
	}
	for _, tc := range cases {
		img := randImage(rng, tc.w, tc.h, tc.span)
		for _, maxColors := range []int{2, 3, 5, 17, 64, 1000} {
			if !sameImage(Quantize(img, maxColors), naiveQuantize(img, maxColors)) {
				t.Errorf("%dx%d span=%d maxColors=%d: 结果和 naiveQuantize 不一致",
					tc.w, tc.h, tc.span, maxColors)
			}
		}
	}
}

func naiveRangeOf(pts []colorCount, ch int) int {
	minV, maxV := 255, 0
	for _, p := range pts {
		v := int(channel(p.c, ch))
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	return maxV - minV
}

func naiveScore(pts []colorCount) int {
	r := naiveRangeOf(pts, 0)
	if g := naiveRangeOf(pts, 1); g > r {
		r = g
	}
	if bl := naiveRangeOf(pts, 2); bl > r {
		r = bl
	}
	return r * len(pts)
}

func naiveSplit(pts []colorCount) ([]colorCount, []colorCount) {
	ch, best := 0, -1
	for i := 0; i < 3; i++ {
		if r := naiveRangeOf(pts, i); r > best {
			best, ch = r, i
		}
	}
	slices.SortFunc(pts, func(p, q colorCount) int {
		if d := int(channel(p.c, ch)) - int(channel(q.c, ch)); d != 0 {
			return d
		}
		return int(colorKey(p.c)) - int(colorKey(q.c))
	})

	total := 0
	for _, p := range pts {
		total += p.n
	}
	half, sum, mid := total/2, 0, 1
	for i, p := range pts {
		sum += p.n
		if sum >= half {
			mid = i + 1
			break
		}
	}
	if mid < 1 {
		mid = 1
	}
	if mid > len(pts)-1 {
		mid = len(pts) - 1
	}
	return pts[:mid], pts[mid:]
}

func naiveQuantize(img *image.NRGBA, maxColors int) *image.NRGBA {
	if maxColors < 2 {
		maxColors = 2
	}
	b := img.Bounds()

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
	slices.SortFunc(points, func(p, q colorCount) int {
		return int(colorKey(p.c)) - int(colorKey(q.c))
	})

	boxes := [][]colorCount{points}
	for len(boxes) < maxColors {
		idx, best := -1, -1
		for i, pts := range boxes {
			if len(pts) < 2 {
				continue
			}
			if s := naiveScore(pts); s > best {
				best, idx = s, i
			}
		}
		if idx < 0 {
			break
		}
		a, c := naiveSplit(boxes[idx])
		boxes = append(boxes[:idx], boxes[idx+1:]...)
		boxes = append(boxes, a, c)
	}

	palette := make([]color.NRGBA, 0, len(boxes))
	for _, pts := range boxes {
		var sr, sg, sb, total int
		for _, p := range pts {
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

	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			best, bestD := palette[0], dist2(c, palette[0])
			for _, p := range palette[1:] {
				if d := dist2(c, p); d < bestD {
					best, bestD = p, d
				}
			}
			out.SetNRGBA(x, y, best)
		}
	}
	return out
}

func TestScaleNearest(t *testing.T) {
	// 3×2 的图，每个像素颜色都不一样
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			src.SetNRGBA(x, y, rgb(uint8(x+1), uint8(y+1), 0))
		}
	}

	// 放大到 4×3：第 x 列取源列 x*3/4，即 0,0,1,2；第 y 行取源行 y*2/3，即 0,0,1
	t.Run("非整数倍放大", func(t *testing.T) {
		got := ScaleNearest(src, 4, 3)
		wantCols := []int{0, 0, 1, 2}
		wantRows := []int{0, 0, 1}
		for y, sy := range wantRows {
			for x, sx := range wantCols {
				if c, want := pixel(t, got, x, y), rgb(uint8(sx+1), uint8(sy+1), 0); c != want {
					t.Errorf("(%d,%d) = %v, want %v（源列 %d 源行 %d）", x, y, c, want, sx, sy)
				}
			}
		}
	})

	t.Run("缩到 1×1", func(t *testing.T) {
		if c := pixel(t, ScaleNearest(src, 1, 1), 0, 0); c != rgb(1, 1, 0) {
			t.Errorf("1×1 = %v, want 左上角 (1,1,0)", c)
		}
	})

	t.Run("尺寸不是正数", func(t *testing.T) {
		for _, tc := range []struct {
			w, h int
			want image.Rectangle
		}{
			{0, 5, image.Rect(0, 0, 0, 5)},
			{5, 0, image.Rect(0, 0, 5, 0)},
			{-3, 2, image.Rect(0, 0, 0, 2)},
			{2, -3, image.Rect(0, 0, 2, 0)},
		} {
			got := ScaleNearest(src, tc.w, tc.h)
			if got.Bounds() != tc.want || len(got.Pix) != 0 {
				t.Errorf("ScaleNearest(%d,%d) = %v, want 空图 %v", tc.w, tc.h, got.Bounds(), tc.want)
			}
		}
	})

	t.Run("RGBA 类型的图", func(t *testing.T) {
		rgba := image.NewRGBA(image.Rect(0, 0, 3, 2))
		for y := 0; y < 2; y++ {
			for x := 0; x < 3; x++ {
				rgba.Set(x, y, color.NRGBAModel.Convert(src.At(x, y)))
			}
		}
		if got, want := ScaleNearest(rgba, 6, 4), ScaleNearest(src, 6, 4); !sameImage(got, want) {
			t.Errorf("*image.RGBA 放大的结果和 NRGBA 不一致")
		}
	})

	t.Run("子图", func(t *testing.T) {
		big := image.NewNRGBA(image.Rect(0, 0, 8, 8))
		for y := 0; y < 2; y++ {
			for x := 0; x < 3; x++ {
				big.SetNRGBA(4+x, 3+y, rgb(uint8(x+1), uint8(y+1), 0))
			}
		}
		sub := big.SubImage(image.Rect(4, 3, 7, 5)).(*image.NRGBA)
		if got, want := ScaleNearest(sub, 4, 3), ScaleNearest(src, 4, 3); !sameImage(got, want) {
			t.Errorf("子图放大的结果不一致")
		}
	})
}

func TestUniqueColors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	img.SetNRGBA(0, 0, rgb(1, 2, 3))
	img.Pix[3] = 0 // 透明度不同不算两种颜色
	img.SetNRGBA(1, 0, rgb(1, 2, 3))
	img.SetNRGBA(2, 0, rgb(1, 2, 4))
	img.SetNRGBA(3, 0, rgb(9, 9, 9))
	if got := UniqueColors(img); got != 3 {
		t.Errorf("UniqueColors = %d, want 3", got)
	}
	if got := UniqueColors(image.NewNRGBA(image.Rect(0, 0, 0, 0))); got != 0 {
		t.Errorf("空图颜色数 = %d, want 0", got)
	}
}

func TestApply(t *testing.T) {
	// 41×23 故意不被 block 整除，输出也应该和原图一样大
	for _, size := range [][2]int{{40, 24}, {41, 23}} {
		w, h := size[0], size[1]
		src := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				src.SetNRGBA(x, y, rgb(uint8(x*6), uint8(y*10), uint8(x+y)))
			}
		}

		var buf bytes.Buffer
		if err := Encode(&buf, src); err != nil {
			t.Fatalf("Encode: %v", err)
		}
		decoded, err := Decode(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}

		got, err := Apply(decoded, Options{Block: 4, Levels: 4})
		if err != nil {
			t.Fatalf("Apply(%dx%d): %v", w, h, err)
		}
		if want := image.Rect(0, 0, w, h); got.Bounds() != want {
			t.Errorf("Apply(%dx%d) 输出范围 = %v, want %v", w, h, got.Bounds(), want)
		}
		if n := UniqueColors(got); n > MaxColors(4) {
			t.Errorf("Apply(%dx%d) 用了 %d 种颜色，上限 %d", w, h, n, MaxColors(4))
		}

		want := ScaleNearest(Quantize(Pixelate(decoded, 4), MaxColors(4)), w, h)
		if !sameImage(got, want) {
			t.Errorf("Apply(%dx%d) 和三步分开跑的结果不一致", w, h)
		}
	}
}
