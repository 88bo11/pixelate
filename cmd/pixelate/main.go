package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/88bo11/pixelate"
)

func main() {
	in := flag.String("in", "", "输入图片路径（png/jpg）")
	out := flag.String("out", "", "输出 png 路径")
	style := flag.String("style", "pixel", "风格，见下面列表")
	variant := flag.String("variant", "", "风格的配色，只有掌机风格有")
	block := flag.Int("block", 0, "像素块边长，小于 1 时用风格的默认值")
	levels := flag.Int("levels", 0, "每通道量化档数（颜色上限为 levels^3），小于 2 时用风格的默认值")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "用法: pixelate -in 原图.png -out 输出.png [-style pixel] [-block 8] [-levels 4]\n\n参数:")
		flag.PrintDefaults()
		fmt.Fprintln(out, "\n风格:")
		for _, st := range pixelate.Styles {
			fmt.Fprintf(out, "  %-9s %s（%s，默认块 %d", st.ID, st.Name, st.Blurb, st.DefaultBlock)
			if st.DefaultLevels > 0 {
				fmt.Fprintf(out, "、档数 %d", st.DefaultLevels)
			}
			if len(st.Variants) > 0 {
				ids := make([]string, len(st.Variants))
				for i, v := range st.Variants {
					ids[i] = v.ID
				}
				fmt.Fprintf(out, "，配色 %s", strings.Join(ids, " / "))
			}
			fmt.Fprintln(out, "）")
		}
	}
	flag.Parse()

	if *in == "" || *out == "" {
		log.Fatal("必须提供 -in 和 -out")
	}
	o, err := pixelate.Resolve(pixelate.Options{
		Style:   *style,
		Variant: *variant,
		Block:   *block,
		Levels:  *levels,
	})
	if err != nil {
		log.Fatal(err)
	}
	if o.Block > 128 || o.Levels > 16 {
		log.Fatal("-block 需 ≤128，-levels 需 ≤16")
	}

	f, err := os.Open(*in)
	if err != nil {
		log.Fatalf("打开输入失败: %v", err)
	}
	defer f.Close()
	src, err := pixelate.Decode(f)
	if err != nil {
		log.Fatalf("解码失败: %v", err)
	}

	dst, err := pixelate.Apply(src, o)
	if err != nil {
		log.Fatal(err)
	}

	// 先编码再写文件，出错时不会留下半个 PNG
	var buf bytes.Buffer
	if err := pixelate.Encode(&buf, dst); err != nil {
		log.Fatalf("编码 png 失败: %v", err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o666); err != nil {
		log.Fatalf("写入输出失败: %v", err)
	}

	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	st, _ := pixelate.FindStyle(o.Style)
	detail := fmt.Sprintf("块 %d", o.Block)
	if st.DefaultLevels > 0 {
		detail += fmt.Sprintf("，档数 %d", o.Levels)
	}
	if o.Variant != "" {
		detail += "，配色 " + o.Variant
	}
	fmt.Printf("%dx%d -> %dx%d 块 -> %dx%d, %s（%s）\n",
		w, h, (w+o.Block-1)/o.Block, (h+o.Block-1)/o.Block, w, h, st.Name, detail)
}
