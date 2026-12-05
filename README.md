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
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-in` | 必填 | 输入图片，PNG / JPEG |
| `-out` | 必填 | 输出 PNG 的路径 |
| `-block` | `8` | 像素块边长，越大越“马赛克” |
| `-levels` | `4` | 每个通道的档数，颜色上限是它的三次方：4 是 64 色，8 是 512 色，16 是 4096 色 |

### 网页

```bash
go run ./cmd/pixelate-web
```

打开 <http://localhost:8891>，把图片拖进去。端口被占了就换一个：

```bash
go run ./cmd/pixelate-web -addr :9000
```

页面是 `go:embed` 编进二进制的，所以编译出来只有一个文件：

```bash
go build -o pixelate ./cmd/pixelate
go build -o pixelate-web ./cmd/pixelate-web
```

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
        S2 --> S3[3 Quantize<br/>量化]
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
| 量化 | `Quantize` | median cut：统计颜色，反复对半切到够数为止，每份取加权平均色，再把每个像素换成离它最近的那个 |
| 最近邻放大 | `ScaleNearest` | 按原图尺寸取最近的源像素放大回去，输出和原图一样大 |

median cut 是顺着图片自己的颜色分布切的，渐变处不会出现按通道均匀切格那种网格状色带。

如果想在自己的程序里用：

```go
src, err := pixelate.Decode(file)
if err != nil {
	log.Fatal(err)
}
dst := pixelate.Apply(src, 8, 8) // 块边长 8，最多 512 色
pixelate.Encode(outFile, dst)
```

## 项目结构

```
.
├── pixelate.go             # 算法
├── pixelate_test.go        # 单元测试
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
- `block` 是 2–32，`levels` 是 2–16，命令行没有这两个上限
