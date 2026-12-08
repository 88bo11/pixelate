package pixelate

import (
	"fmt"
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// synthImage 造一张渐变加噪点的图，颜色比较多，量化起来最花时间。
func synthImage(w, h, noise int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(1))
	clamp := func(v int) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := rng.Intn(noise*2+1) - noise
			m.SetNRGBA(x, y, color.NRGBA{
				R: clamp(x*256/w + n),
				G: clamp(y*256/h + n),
				B: clamp((x+y)*128/w + n),
				A: 255,
			})
		}
	}
	return m
}

// 跑法：go test -bench . -run ^$
func BenchmarkApply(b *testing.B) {
	img := synthImage(1920, 1080, 6)
	for _, block := range []int{8, 4, 2} {
		b.Run(fmt.Sprintf("block=%d", block), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Apply(img, Options{Block: block, Levels: 16})
			}
		})
	}
}

// 每种风格用默认参数跑一遍，1920×1080 的图。
func BenchmarkStyles(b *testing.B) {
	img := synthImage(1920, 1080, 6)
	for _, st := range Styles {
		b.Run(st.ID, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Apply(img, Options{Style: st.ID})
			}
		})
	}
}
