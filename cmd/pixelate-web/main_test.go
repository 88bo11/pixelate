package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/88bo11/pixelate"
)

// testPNG 造一张 24×16 的渐变图，编码成 PNG。
func testPNG(t *testing.T) []byte {
	t.Helper()
	src := image.NewNRGBA(image.Rect(0, 0, 24, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 16), B: uint8(x * y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// post 模拟页面的表单提交，img 为 nil 时不带 image 字段。
func post(t *testing.T, fields map[string]string, img []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	if img != nil {
		fw, _ := w.CreateFormFile("image", "a.png")
		fw.Write(img)
	}
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/convert", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	convert(rec, req)
	return rec
}

func TestConvertStyles(t *testing.T) {
	img := testPNG(t)
	for _, st := range pixelate.Styles {
		fields := map[string]string{"style": st.ID}
		if st.DefaultVariant != "" {
			fields["variant"] = st.DefaultVariant
		}
		rec := post(t, fields, img)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: 状态码 %d，%s", st.ID, rec.Code, rec.Body)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != "image/png" {
			t.Errorf("%s: Content-Type = %q", st.ID, got)
		}
		if got := rec.Header().Get("X-Output-Size"); got != "24x16" {
			t.Errorf("%s: X-Output-Size = %q, want 24x16", st.ID, got)
		}
		want := strconv.Itoa(pixelate.ColorCap(pixelate.Options{Style: st.ID}))
		if got := rec.Header().Get("X-Color-Cap"); got != want {
			t.Errorf("%s: X-Color-Cap = %q, want %q", st.ID, got, want)
		}
		out, err := pixelate.Decode(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Errorf("%s: 返回的不是能解码的 PNG: %v", st.ID, err)
			continue
		}
		if out.Bounds() != image.Rect(0, 0, 24, 16) {
			t.Errorf("%s: 输出尺寸 %v", st.ID, out.Bounds())
		}
	}
}

func TestConvertErrors(t *testing.T) {
	img := testPNG(t)
	for _, tc := range []struct {
		name   string
		fields map[string]string
		img    []byte
		code   int
	}{
		{"未知风格", map[string]string{"style": "nope"}, img, http.StatusBadRequest},
		{"经典像素带配色", map[string]string{"style": "pixel", "variant": "green"}, img, http.StatusBadRequest},
		{"未知配色", map[string]string{"style": "handheld", "variant": "nope"}, img, http.StatusBadRequest},
		{"块太大", map[string]string{"block": "129"}, img, http.StatusBadRequest},
		{"档数太多", map[string]string{"levels": "17"}, img, http.StatusBadRequest},
		{"不是图片", nil, []byte("hello"), http.StatusUnsupportedMediaType},
		{"缺少 image 字段", map[string]string{"style": "pixel"}, nil, http.StatusBadRequest},
	} {
		rec := post(t, tc.fields, tc.img)
		if rec.Code != tc.code {
			t.Errorf("%s: 状态码 %d，want %d（%s）", tc.name, rec.Code, tc.code, strings.TrimSpace(rec.Body.String()))
		}
	}
}
