package pixelate

import (
	"fmt"
	"image/color"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 页面里的风格表、默认参数和配色都是手写的，这里核对它和 Go 里的表没有走散。
func TestPageMatchesStyles(t *testing.T) {
	data, err := os.ReadFile("cmd/pixelate-web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)

	tile := regexp.MustCompile(`<label class="tile" data-style="([a-z0-9-]+)" data-block="(\d+)" data-levels="(\d+)"(?: data-variants="([a-z,]*)")?(?: data-palette="[a-z]+")?>`)
	name := regexp.MustCompile(`<span class="t-name">([^<]+)</span>`)
	blurb := regexp.MustCompile(`<span class="t-blurb">([^<]+)</span>`)

	matches := tile.FindAllStringSubmatchIndex(page, -1)
	if len(matches) != len(Styles) {
		t.Fatalf("页面里有 %d 个风格贴片，Go 里有 %d 种风格", len(matches), len(Styles))
	}
	for i, st := range Styles {
		m := matches[i]
		text := func(re *regexp.Regexp) string {
			hit := re.FindStringSubmatch(page[m[0]:])
			if hit == nil {
				t.Fatalf("%s: 贴片里找不到 %v", st.ID, re)
			}
			return hit[1]
		}
		group := func(n int) string {
			if m[2*n] < 0 {
				return ""
			}
			return page[m[2*n]:m[2*n+1]]
		}

		if group(1) != st.ID || text(name) != st.Name || text(blurb) != st.Blurb {
			t.Errorf("第 %d 个贴片是 %s / %s / %s，Go 里是 %s / %s / %s",
				i, group(1), text(name), text(blurb), st.ID, st.Name, st.Blurb)
		}
		if group(2) != strconv.Itoa(st.DefaultBlock) {
			t.Errorf("%s: 页面默认块 %s，Go 里是 %d", st.ID, group(2), st.DefaultBlock)
		}
		if group(3) != strconv.Itoa(st.DefaultLevels) {
			t.Errorf("%s: 页面默认档数 %s，Go 里是 %d", st.ID, group(3), st.DefaultLevels)
		}
		var ids []string
		for _, v := range st.Variants {
			ids = append(ids, v.ID)
		}
		if group(4) != strings.Join(ids, ",") {
			t.Errorf("%s: 页面配色 %q，Go 里是 %q", st.ID, group(4), strings.Join(ids, ","))
		}
	}

	// 默认选中的是第一种风格
	if def := regexp.MustCompile(`<input type="radio" name="style" value="([a-z0-9-]+)" checked>`).FindStringSubmatch(page); def == nil || def[1] != Styles[0].ID {
		t.Errorf("页面默认选中的风格不是 %s", Styles[0].ID)
	}

	// 配色的单选按钮和色值
	for _, st := range Styles {
		if len(st.Variants) == 0 {
			continue
		}
		for _, v := range st.Variants {
			radio := regexp.MustCompile(`<input type="radio" name="variant" value="` + v.ID + `" data-name="([^"]+)"( checked)?>`).FindStringSubmatch(page)
			if radio == nil {
				t.Errorf("页面里没有配色 %s 的单选按钮", v.ID)
				continue
			}
			if radio[1] != v.Name {
				t.Errorf("配色 %s 在页面上叫 %s，Go 里叫 %s", v.ID, radio[1], v.Name)
			}
			if (radio[2] != "") != (v.ID == st.DefaultVariant) {
				t.Errorf("配色 %s 的默认选中状态和 Go 不一致", v.ID)
			}
			pal := handheldPalettes[v.ID]
			for i, c := range pal {
				css := regexp.MustCompile(`--pal-` + v.ID + `-` + strconv.Itoa(i) + `:\s*(#[0-9a-f]{6})`).FindStringSubmatch(page)
				if css == nil || css[1] != hex(c) {
					t.Errorf("配色 %s 第 %d 色：页面 %q，Go 里 %s", v.ID, i, css, hex(c))
				}
			}
		}
	}
	for i, c := range consolePalette {
		css := regexp.MustCompile(`--con-` + strconv.Itoa(i) + `:\s*(#[0-9a-f]{6})`).FindStringSubmatch(page)
		if css == nil || css[1] != hex(c) {
			t.Errorf("16 色调色板第 %d 色：页面 %q，Go 里 %s", i, css, hex(c))
		}
	}
}

func hex(c color.NRGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
