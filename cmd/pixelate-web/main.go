// pixelate-web 是网页版：一个页面加一个 /api/convert 接口，
// 页面用 go:embed 编进二进制，跑起来只需要这一个文件。
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"image"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/88bo11/pixelate"
)

//go:embed index.html
var indexHTML []byte

const (
	maxUpload = 32 << 20   // 请求体上限
	maxPixels = 50_000_000 // 只看文件头就能知道的尺寸，先挡掉，不然小文件也能解出超大图
)

func convert(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		http.Error(w, "表单过大或解析失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	fh, _, err := r.FormFile("image")
	if err != nil {
		http.Error(w, "缺少 image 字段", http.StatusBadRequest)
		return
	}
	defer fh.Close()

	data, err := io.ReadAll(fh)
	if err != nil {
		http.Error(w, "读取文件失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		http.Error(w, "只支持 png / jpg", http.StatusUnsupportedMediaType)
		return
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		http.Error(w, "图片尺寸过大（最多 5000 万像素）", http.StatusBadRequest)
		return
	}

	block, _ := strconv.Atoi(r.FormValue("block"))
	levels, _ := strconv.Atoi(r.FormValue("levels"))
	o, err := pixelate.Resolve(pixelate.Options{
		Style:   r.FormValue("style"),
		Variant: r.FormValue("variant"),
		Block:   block,
		Levels:  levels,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if o.Block > 128 || o.Levels > 16 {
		http.Error(w, "block 需 ≤128，levels 需 ≤16", http.StatusBadRequest)
		return
	}

	src, err := pixelate.Decode(bytes.NewReader(data))
	if err != nil {
		http.Error(w, "解码失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	dst, err := pixelate.Apply(src, o)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var buf bytes.Buffer
	if err := pixelate.Encode(&buf, dst); err != nil {
		http.Error(w, "编码 png 失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Output-Size", fmt.Sprintf("%dx%d", dst.Bounds().Dx(), dst.Bounds().Dy()))
	w.Header().Set("X-Color-Cap", strconv.Itoa(pixelate.ColorCap(o)))
	w.Write(buf.Bytes())
}

func main() {
	addr := flag.String("addr", ":8891", "监听地址")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("POST /api/convert", convert)

	host := *addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}
	log.Printf("pixelate web → http://%s", host)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}
