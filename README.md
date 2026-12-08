# pixelate

[![Go Reference](https://pkg.go.dev/badge/github.com/88bo11/pixelate.svg)](https://pkg.go.dev/github.com/88bo11/pixelate)
[![CI](https://github.com/88bo11/pixelate/actions/workflows/ci.yml/badge.svg)](https://github.com/88bo11/pixelate/actions/workflows/ci.yml)

把图片转成像素风，有命令行和网页两种用法。只用了 Go 标准库。

![网页界面](docs/screenshot.jpg)

## 用法

需要 Go 1.22 以上。

### 命令行

```bash
go run ./cmd/pixelate -in photo.jpg -out pixel.png
go run ./cmd/pixelate -in photo.jpg -out handheld.png -style handheld -variant amber
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-in` | 必填 | 输入图片，PNG / JPEG |
| `-out` | 必填 | 输出 PNG 的路径 |
| `-style` | `pixel` | 风格，见下方风格表 |
| `-variant` | 空 | 风格的配色，只有掌机风格有 |
| `-block` | `0` | 像素块边长，`0` 用该风格的默认值 |
| `-levels` | `0` | 每个通道的档数，`0` 用该风格的默认值 |

`-h` 会列出全部风格和它们的默认参数。

### 网页

```bash
go run ./cmd/pixelate-web
```

打开 <http://localhost:8891>，把图片拖进去。页面上可以选风格、调参数、拖动分割线对比原图和结果，还能一键把 7 种风格并排生成。端口被占了就换一个：

```bash
go run ./cmd/pixelate-web -addr :9000
```

页面是 `go:embed` 编进二进制的，所以编译出来只有一个文件：

```bash
go build -o pixelate ./cmd/pixelate
go build -o pixelate-web ./cmd/pixelate-web
```

## 风格

| 标识 | 名称 | 做法 | 可调参数 |
| --- | --- | --- | --- |
| `pixel` | 经典像素 | 块平均 + median cut 量化 | 块大小、档数 |
| `handheld` | 掌机绿屏 | 4 阶亮度有序抖动，套 4 色液晶屏，叠一层点阵格 | 块大小、配色 |
| `console` | 8-bit 主机 | 每个色块映射到固定的 16 色调色板 | 块大小 |
| `dither` | 抖动 | Bayer 有序抖动，色相取整、亮度抖动 | 块大小、档数 |
| `outline` | 描边 | 自适应调色板 + 反差大的边缘画描边 + 加饱和 | 块大小、档数 |
| `led` | 点阵灯 | 每个色块画成发光的圆点灯珠，深色底 | 块大小、档数 |
| `crt` | 显像管 | 经典像素 + 扫描线、暗角、轻微溢光 | 块大小、档数 |

掌机风格有四种配色：`green` 绿屏、`gray` 黑白、`amber` 琥珀、`blue` 海蓝。

## 原理

命令行和网页都只是入口，算法在根目录的 `pixelate` 包里：

```mermaid
flowchart TB
    IN[原图<br/>PNG / JPEG]

    subgraph entries[两种入口]
        CLI[命令行入口<br/>cmd/pixelate<br/>-in 读入 · -out 写出 PNG]
        WEB[网页入口<br/>cmd/pixelate-web<br/>POST /api/convert]
    end

    subgraph lib[pixelate 包]
        direction LR
        S1[1 Decode<br/>解码] --> S2[2 Pixelate<br/>块平均]
        S2 --> S3[3 Apply<br/>风格化]
        S3 --> S4[4 ScaleNearest<br/>最近邻放大]
    end

    OUT[Encode：输出 PNG<br/>尺寸与原图一致]
    PAGE[回到页面<br/>预览 / 下载]

    IN --> CLI
    IN --> WEB
    CLI --> lib
    WEB --> lib
    lib --> OUT
    OUT -. 网页版：PNG 响应 .-> PAGE
```

四步各对应一个函数：

| 步骤 | 函数 | 做什么 |
| --- | --- | --- |
| 解码 | `Decode` | 读入 PNG / JPEG |
| 块平均 | `Pixelate` | 按 `block × block` 分块，每块取平均色，透明部分先叠到白底上 |
| 风格化 | `Apply` | 按选中的风格处理：量化、抖动、描边、灯珠、扫描线都在这步 |
| 最近邻放大 | `ScaleNearest` | 按原图尺寸取最近的源像素放大回去，输出和原图一样大 |

经典像素、描边、点阵灯内部会用到 median cut 量化（`Quantize`）：统计颜色，反复对半切到够数为止，每份取加权平均色，再把每个像素换成离它最近的那个。它是顺着图片自己的颜色分布切的，渐变处不会出现按通道均匀切格那种网格状色带。

如果想在自己的程序里用：

```go
src, err := pixelate.Decode(file)
if err != nil {
	log.Fatal(err)
}
dst, err := pixelate.Apply(src, pixelate.Options{
	Style:   "handheld",
	Variant: "amber",
	Block:   6,
	Levels:  0, // 掌机风格不看档数
})
if err != nil {
	log.Fatal(err)
}
pixelate.Encode(outFile, dst)
```

全部风格见 `pixelate.Styles`，`ColorCap(o)` 返回一组参数下最多能出现多少种颜色。

## 项目结构

```
.
├── pixelate.go             # 基础算法：Decode / Pixelate / Quantize / ScaleNearest
├── styles.go               # 风格：Options / Apply / Styles / ColorCap
├── pixelate_test.go        # 基础算法测试
├── styles_test.go          # 各风格的测试
├── page_test.go            # 网页里的风格表和 Go 里的一致性
├── pixelate_bench_test.go  # 基准测试
├── cmd/
│   ├── pixelate/           # 命令行
│   └── pixelate-web/       # 网页，index.html 也在这里
├── docs/screenshot.jpg
└── .github/workflows/ci.yml
```

## 开发

```bash
go test ./...
go test -bench . -run ^$
go vet ./...
```

## 网页版的几个限制

- 上传最大 32 MB
- 原图最多 5000 万像素，只读文件头就能判断
- 服务端限制 `block` ≤ 128、`levels` ≤ 16；页面上的滑块范围更小

## 许可证

[MIT](LICENSE)
