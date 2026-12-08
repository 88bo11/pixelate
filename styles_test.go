package pixelate

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"testing"
)

// solidImage 造一张纯色图。
func solidImage(w, h int, c color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

// gradientImage 造一张从左黑到右白的横向渐变图。
func gradientImage(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(x * 255 / (w - 1))
			m.SetNRGBA(x, y, rgb(v, v, v))
		}
	}
	return m
}

func inPalette(pal []color.NRGBA, c color.NRGBA) bool {
	for _, p := range pal {
		if p == c {
			return true
		}
	}
	return false
}

func TestResolve(t *testing.T) {
	cases := []struct {
		name string
		in   Options
		want Options
	}{
		{"空参数是经典像素", Options{}, Options{Style: "pixel", Block: 8, Levels: 16}},
		{"抖动的默认值", Options{Style: "dither"}, Options{Style: "dither", Block: 4, Levels: 4}},
		{"掌机默认绿屏，不看档数", Options{Style: "handheld", Levels: 9}, Options{Style: "handheld", Variant: "green", Block: 6, Levels: 0}},
		{"指定配色", Options{Style: "handheld", Variant: "amber"}, Options{Style: "handheld", Variant: "amber", Block: 6, Levels: 0}},
		{"写明的参数不会被改", Options{Style: "pixel", Block: 5, Levels: 7}, Options{Style: "pixel", Block: 5, Levels: 7}},
	}
	for _, tc := range cases {
		got, err := Resolve(tc.in)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: 得到 %+v, want %+v", tc.name, got, tc.want)
		}
	}

	for name, o := range map[string]Options{
		"未知风格":     {Style: "nope"},
		"经典像素没有配色": {Style: "pixel", Variant: "green"},
		"掌机没有这个配色": {Style: "handheld", Variant: "nope"},
	} {
		if _, err := Resolve(o); err == nil {
			t.Errorf("%s: 应当报错", name)
		}
	}
}

func TestStylesTable(t *testing.T) {
	seen := map[string]bool{}
	for _, st := range Styles {
		if seen[st.ID] {
			t.Errorf("风格 %q 重复了", st.ID)
		}
		seen[st.ID] = true
		if _, ok := styleFuncs[st.ID]; !ok {
			t.Errorf("风格 %q 没有实现", st.ID)
		}
		if st.DefaultBlock < 1 {
			t.Errorf("风格 %q 的默认块大小不对", st.ID)
		}
		variants := map[string]bool{}
		for _, v := range st.Variants {
			if variants[v.ID] {
				t.Errorf("风格 %q 的配色 %q 重复了", st.ID, v.ID)
			}
			variants[v.ID] = true
		}
		if len(st.Variants) > 0 && !variants[st.DefaultVariant] {
			t.Errorf("风格 %q 的默认配色 %q 不在配色表里", st.ID, st.DefaultVariant)
		}
		if ColorCap(Options{Style: st.ID}) == 0 {
			t.Errorf("风格 %q 的颜色上限是 0", st.ID)
		}
	}
}

func TestColorCap(t *testing.T) {
	for _, tc := range []struct {
		in   Options
		want int
	}{
		{Options{Style: "pixel", Levels: 4}, 64},
		{Options{Style: "handheld"}, 4},
		{Options{Style: "console"}, 16},
		{Options{Style: "dither"}, 64},
		{Options{Style: "nope"}, 0},
	} {
		if got := ColorCap(tc.in); got != tc.want {
			t.Errorf("ColorCap(%+v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestStylesKeepSize(t *testing.T) {
	src := randImage(rand.New(rand.NewSource(11)), 44, 28, 256)
	for _, st := range Styles {
		for _, size := range [][2]int{{40, 24}, {41, 23}, {1, 1}, {3, 2}, {2, 7}} {
			img := src.SubImage(image.Rect(0, 0, size[0], size[1])).(*image.NRGBA)
			for _, block := range []int{1, 3, 8, 50} {
				for _, levels := range []int{2, 5, 16} {
					o := Options{Style: st.ID, Block: block, Levels: levels}
					got, err := Apply(img, o)
					if err != nil {
						t.Fatalf("%+v: %v", o, err)
					}
					if got.Bounds() != img.Bounds() {
						t.Errorf("%+v: 输出 %v, want %v", o, got.Bounds(), img.Bounds())
					}
				}
			}
		}
	}

	// 空图不该 panic
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	for _, st := range Styles {
		got, err := Apply(empty, Options{Style: st.ID})
		if err != nil || got.Bounds().Dx() != 0 {
			t.Errorf("空图 %s: err=%v, size=%v", st.ID, err, got.Bounds())
		}
	}
}

func TestBayer(t *testing.T) {
	m4 := buildBayer(4)
	want := [][]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	for y := range want {
		for x := range want[y] {
			if math.Abs(m4[y][x]-want[y][x]/16) > 1e-9 {
				t.Fatalf("4×4 表 (%d,%d) = %v, want %v", y, x, m4[y][x], want[y][x]/16)
			}
		}
	}

	seen := map[float64]bool{}
	sum := 0.0
	for _, row := range bayer8 {
		if len(row) != 8 {
			t.Fatalf("每行应有 8 个值，实际 %d", len(row))
		}
		for _, v := range row {
			if v < 0 || v >= 1 {
				t.Fatalf("阈值 %v 不在 [0,1) 里", v)
			}
			if seen[v] {
				t.Fatalf("阈值 %v 重复了", v)
			}
			seen[v] = true
			sum += v
		}
	}
	// 64 个不同的值均匀铺在 0 到 1 之间，平均值略低于 0.5
	if math.Abs(sum/64-63.0/128) > 1e-9 {
		t.Errorf("阈值平均值 = %v, want %v", sum/64, 63.0/128)
	}
}

func TestStyleHandheld(t *testing.T) {
	pal := handheldPalettes["green"]
	src := gradientImage(64, 48)
	got, err := Apply(src, Options{Style: "handheld", Block: 8})
	if err != nil {
		t.Fatal(err)
	}

	// 每个格子中间的像素必须是配色里的颜色（格子边缘画了点阵线，不算）
	used := map[color.NRGBA]bool{}
	for sy := 0; sy < 6; sy++ {
		for sx := 0; sx < 8; sx++ {
			c := got.NRGBAAt(sx*8+3, sy*8+3)
			if !inPalette(pal, c) {
				t.Fatalf("格 (%d,%d) 中间是 %v，不在配色里", sx, sy, c)
			}
			used[c] = true
		}
	}
	if len(used) < 3 {
		t.Errorf("渐变图只用到 %d 种颜色，抖动可能没生效", len(used))
	}

	// 亮度正好落在两档中间的灰，应该一半亮档一半暗档
	gray, _ := Apply(solidImage(64, 64, rgb(128, 128, 128)), Options{Style: "handheld", Block: 1})
	dark, light := 0, 0
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			switch gray.NRGBAAt(x, y) {
			case pal[1]:
				dark++
			case pal[2]:
				light++
			}
		}
	}
	if dark != 32*64 || light != 32*64 {
		t.Errorf("中灰抖动：暗档 %d 个，亮档 %d 个，want 各 2048", dark, light)
	}

	// 纯黑和纯白不该被抖动
	black, _ := Apply(solidImage(16, 16, rgb(0, 0, 0)), Options{Style: "handheld", Block: 2})
	white, _ := Apply(solidImage(16, 16, rgb(255, 255, 255)), Options{Style: "handheld", Block: 2})
	if c := black.NRGBAAt(5, 5); c != pal[0] {
		t.Errorf("纯黑变成 %v", c)
	}
	if c := white.NRGBAAt(5, 5); c != pal[3] {
		t.Errorf("纯白变成 %v", c)
	}

	// 每种配色的结果都不一样
	base, _ := Apply(src, Options{Style: "handheld", Variant: "green", Block: 4})
	handheld, _ := FindStyle("handheld")
	for _, v := range handheld.Variants {
		other, err := Apply(src, Options{Style: "handheld", Variant: v.ID, Block: 4})
		if err != nil {
			t.Fatal(err)
		}
		if same, want := sameImage(base, other), v.ID == "green"; same != want {
			t.Errorf("配色 %s：和绿屏相同 = %v，want %v", v.ID, same, want)
		}
	}
}

// patchImage 造一张由纯色方块拼成的图，colors 依次横着排，每块 side×side。
func patchImage(side int, colors ...color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, side*len(colors), side))
	for i, c := range colors {
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				m.SetNRGBA(i*side+x, y, c)
			}
		}
	}
	return m
}

func TestStyleConsole(t *testing.T) {
	src := patchImage(8,
		rgb(255, 0, 0), rgb(0, 255, 0), rgb(0, 0, 255), rgb(255, 255, 0), rgb(0, 255, 255),
		rgb(255, 0, 255), rgb(255, 128, 0), rgb(128, 0, 255), rgb(255, 255, 255), rgb(0, 0, 0))
	got, err := Apply(src, Options{Style: "console", Block: 4})
	if err != nil {
		t.Fatal(err)
	}
	used := map[color.NRGBA]bool{}
	for y := 0; y < got.Bounds().Dy(); y++ {
		for x := 0; x < got.Bounds().Dx(); x++ {
			c := got.NRGBAAt(x, y)
			if !inPalette(consolePalette, c) {
				t.Fatalf("(%d,%d) 是 %v，不在 16 色里", x, y, c)
			}
			used[c] = true
		}
	}
	if len(used) < 8 {
		t.Errorf("十种颜色只映射到 %d 种，太少了", len(used))
	}

	// 纯红应该映射到调色板里的红，纯白纯黑原样保留
	red, _ := Apply(solidImage(8, 8, rgb(255, 0, 0)), Options{Style: "console", Block: 4})
	if c := red.NRGBAAt(4, 4); c != rgb(0xe5, 0x48, 0x4d) && c != rgb(0x8e, 0x2b, 0x3c) {
		t.Errorf("纯红映射到 %v", c)
	}
	if c := got.NRGBAAt(68, 4); c != consolePalette[3] {
		t.Errorf("纯白映射到 %v", c)
	}
	if c := got.NRGBAAt(76, 4); c != consolePalette[0] {
		t.Errorf("纯黑映射到 %v", c)
	}
}

func TestStyleDither(t *testing.T) {
	levels := []uint8{0, 64, 128, 191, 255}
	got, err := Apply(gradientImage(80, 8), Options{Style: "dither", Block: 1, Levels: 5})
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 80; x++ {
			c := got.NRGBAAt(x, y)
			for _, v := range []uint8{c.R, c.G, c.B} {
				if !containsByte(levels, v) {
					t.Fatalf("(%d,%d) 通道值 %d 不在 5 档里", x, y, v)
				}
			}
		}
	}

	// 每 8 列算一次平均亮度（8×8 正好把每种阈值都用一遍），从左到右不该下降
	for band := 1; band < 10; band++ {
		prev, cur := bandMean(got, band-1), bandMean(got, band)
		if cur+1e-9 < prev {
			t.Errorf("第 %d 组的平均亮度 %v 比前一组 %v 低", band, cur, prev)
		}
	}
	if first, last := bandMean(got, 0), bandMean(got, 9); first > 0.2 || last < 0.8 {
		t.Errorf("两端平均亮度 %v / %v，黑和白没有被保留", first, last)
	}

	// 纯黑纯白在任何档数下都不变
	for _, l := range []int{2, 3, 9, 16} {
		black, _ := Apply(solidImage(8, 8, rgb(0, 0, 0)), Options{Style: "dither", Levels: l})
		white, _ := Apply(solidImage(8, 8, rgb(255, 255, 255)), Options{Style: "dither", Levels: l})
		if c := black.NRGBAAt(3, 3); c != rgb(0, 0, 0) {
			t.Errorf("levels=%d: 纯黑变成 %v", l, c)
		}
		if c := white.NRGBAAt(3, 3); c != rgb(255, 255, 255) {
			t.Errorf("levels=%d: 纯白变成 %v", l, c)
		}
	}

	// 一个不在格点上的颜色，把 64 个阈值都用一遍，混出来的平均色应该接近原色
	var sum [3]float64
	for _, row := range bayer8 {
		for _, t := range row {
			c := ditherColor(rgb(200, 100, 50), 4, t)
			sum[0] += float64(c.R)
			sum[1] += float64(c.G)
			sum[2] += float64(c.B)
		}
	}
	for i, want := range []uint8{200, 100, 50} {
		if got := sum[i] / 64; math.Abs(got-float64(want)) > 16 {
			t.Errorf("通道 %d 混出来平均 %v，离原色 %d 太远", i, got, want)
		}
	}
}

func TestStyleOutline(t *testing.T) {
	lw := 2

	// 纯色图内部不该有描边，只有外框
	flat, err := Apply(solidImage(64, 48, rgb(120, 120, 120)), Options{Style: "outline", Block: 8})
	if err != nil {
		t.Fatal(err)
	}
	for y := lw; y < 48-lw; y++ {
		for x := lw; x < 64-lw; x++ {
			if flat.NRGBAAt(x, y) == ink {
				t.Fatalf("纯色图内部 (%d,%d) 出现了描边", x, y)
			}
		}
	}
	for _, p := range [][2]int{{0, 24}, {63, 24}, {32, 0}, {32, 47}} {
		if flat.NRGBAAt(p[0], p[1]) != ink {
			t.Errorf("外框 (%d,%d) 没有描边", p[0], p[1])
		}
	}

	// 左黑右白，分界处要有竖线
	half := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				half.SetNRGBA(x, y, rgb(0, 0, 0))
			} else {
				half.SetNRGBA(x, y, rgb(255, 255, 255))
			}
		}
	}
	got, _ := Apply(half, Options{Style: "outline", Block: 8})
	for _, x := range []int{31, 32} {
		if got.NRGBAAt(x, 24) != ink {
			t.Errorf("黑白分界 x=%d 没有描边，是 %v", x, got.NRGBAAt(x, 24))
		}
	}
	if got.NRGBAAt(16, 24) != rgb(0, 0, 0) || got.NRGBAAt(48, 24) != rgb(255, 255, 255) {
		t.Errorf("离分界远的地方被画上了描边")
	}

	// 反差很小的两种灰不该描边
	soft := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			if x < 16 {
				soft.SetNRGBA(x, y, rgb(120, 120, 120))
			} else {
				soft.SetNRGBA(x, y, rgb(130, 130, 130))
			}
		}
	}
	got, _ = Apply(soft, Options{Style: "outline", Block: 4})
	if got.NRGBAAt(15, 8) == ink || got.NRGBAAt(16, 8) == ink {
		t.Errorf("灰 120 和 130 之间被描了边")
	}
}

func TestStyleLED(t *testing.T) {
	white, err := Apply(solidImage(32, 24, rgb(255, 255, 255)), Options{Style: "led", Block: 8})
	if err != nil {
		t.Fatal(err)
	}
	for sy := 0; sy < 3; sy++ {
		for sx := 0; sx < 4; sx++ {
			// 格子的角离灯珠最远，只该沾到一点微光
			if c := white.NRGBAAt(sx*8, sy*8); luma(c) > 0.25 {
				t.Fatalf("格 (%d,%d) 的角是 %v，太亮了", sx, sy, c)
			}
			if c := white.NRGBAAt(sx*8+4, sy*8+4); c.R < 200 || c.G < 200 || c.B < 200 {
				t.Fatalf("格 (%d,%d) 中间是 %v，灯没亮", sx, sy, c)
			}
		}
	}
	if c := white.NRGBAAt(0, 0); c == ledOff {
		t.Errorf("白图格子的角完全是底色，微光没有画出来")
	}

	// 黑图的灯是灭的，但还能看出暗点
	black, _ := Apply(solidImage(32, 24, rgb(0, 0, 0)), Options{Style: "led", Block: 8})
	if c := black.NRGBAAt(4, 4); c.R < 0x10 {
		t.Errorf("黑图格中间是 %v，看不到灯板", c)
	}
	if luma(black.NRGBAAt(4, 4)) >= luma(white.NRGBAAt(4, 4)) {
		t.Errorf("黑图的灯比白图还亮")
	}
}

func TestStyleCRT(t *testing.T) {
	got, err := Apply(solidImage(32, 24, rgb(255, 255, 255)), Options{Style: "crt", Block: 8})
	if err != nil {
		t.Fatal(err)
	}
	if top, bottom := luma(got.NRGBAAt(16, 1)), luma(got.NRGBAAt(16, 7)); bottom >= top*0.8 {
		t.Errorf("扫描线没生效：行 1 亮度 %v，行 7 亮度 %v", top, bottom)
	}
	// 比暗角要取扫描线相位相同的位置，不然比的是扫描线
	if center, corner := luma(got.NRGBAAt(16, 9)), luma(got.NRGBAAt(1, 1)); corner >= center {
		t.Errorf("暗角没生效：中间 %v，角上 %v", center, corner)
	}

	// 块太小就不画扫描线，免得整张图被压暗一半
	small, _ := Apply(solidImage(16, 16, rgb(255, 255, 255)), Options{Style: "crt", Block: 1})
	if a, b := luma(small.NRGBAAt(8, 5)), luma(small.NRGBAAt(8, 6)); math.Abs(a-b) > 0.02 {
		t.Errorf("block=1 时相邻两行亮度 %v / %v 差太多", a, b)
	}
}

func TestApplyUnknownStyle(t *testing.T) {
	src := solidImage(8, 8, rgb(1, 2, 3))
	for _, o := range []Options{{Style: "nope"}, {Style: "handheld", Variant: "nope"}} {
		if got, err := Apply(src, o); err == nil || got != nil {
			t.Errorf("Apply(%+v) 应该报错", o)
		}
	}
}

func TestApplyPixelMatchesSteps(t *testing.T) {
	src := randImage(rand.New(rand.NewSource(3)), 40, 24, 256)
	got, err := Apply(src, Options{Style: "pixel", Block: 4, Levels: 4})
	if err != nil {
		t.Fatal(err)
	}
	want := ScaleNearest(Quantize(Pixelate(src, 4), MaxColors(4)), 40, 24)
	if !sameImage(got, want) {
		t.Errorf("经典像素和三步分开跑的结果不一致")
	}
}

// bandMean 算第 i 组（8 列宽）的平均亮度。
func bandMean(img *image.NRGBA, band int) float64 {
	sum := 0.0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := band * 8; x < band*8+8; x++ {
			sum += luma(img.NRGBAAt(x, y))
		}
	}
	return sum / float64(8*img.Bounds().Dy())
}

func containsByte(list []uint8, v uint8) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
