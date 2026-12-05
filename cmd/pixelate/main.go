package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/88bo11/pixelate"
)

func main() {
	in := flag.String("in", "", "输入图片路径（png/jpg）")
	out := flag.String("out", "", "输出 png 路径")
	block := flag.Int("block", 8, "像素块边长")
	levels := flag.Int("levels", 4, "每通道量化档数（颜色上限为 levels^3）")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(),
			"用法: pixelate -in 原图.png -out 输出.png [-block 8] [-levels 4]\n\n参数:")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *in == "" || *out == "" {
		log.Fatal("必须提供 -in 和 -out")
	}
	if *block <= 0 {
		log.Fatal("-block 必须 > 0")
	}
	if *levels < 2 {
		log.Fatal("-levels 必须 >= 2")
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

	small := pixelate.Pixelate(src, *block)
	maxColors := pixelate.MaxColors(*levels)
	quant := pixelate.Quantize(small, maxColors)
	dst := pixelate.ScaleNearest(quant, src.Bounds().Dx(), src.Bounds().Dy())

	// 先编码再写文件，出错时不会留下半个 PNG
	var buf bytes.Buffer
	if err := pixelate.Encode(&buf, dst); err != nil {
		log.Fatalf("编码 png 失败: %v", err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o666); err != nil {
		log.Fatalf("写入输出失败: %v", err)
	}

	fmt.Printf("%dx%d -> %dx%d -> %dx%d, 颜色数 %d (上限 %d)\n",
		src.Bounds().Dx(), src.Bounds().Dy(),
		small.Bounds().Dx(), small.Bounds().Dy(),
		dst.Bounds().Dx(), dst.Bounds().Dy(),
		pixelate.UniqueColors(quant), maxColors)
}
