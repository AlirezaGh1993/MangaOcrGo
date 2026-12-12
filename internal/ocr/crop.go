package ocr

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/draw"

	"mangaserver/internal/tools"
)

const maxCropDimension = 300 // هم‌تراز با getMarkedImageData در utils.js

// CropMark برش ناحیهٔ علامت + ماسک‌کردن بیرون شکل با رنگ پس‌زمینه.
// برخلاف نسخهٔ JS (برش مستطیلی)، متن حباب‌های همسایه وارد OCR نمی‌شود.
func CropMark(img image.Image, mark map[string]any, bg color.RGBA) (image.Image, error) {
	b := tools.MarkBounds(mark)
	if b.Width <= 0 || b.Height <= 0 {
		return nil, fmt.Errorf("محدوده علامت‌گذاری خالی است")
	}
	ib := img.Bounds()
	x0, y0 := b.X, b.Y
	x1, y1 := b.X+b.Width, b.Y+b.Height
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > ib.Dx() {
		x1 = ib.Dx()
	}
	if y1 > ib.Dy() {
		y1 = ib.Dy()
	}
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("محدوده علامت‌گذاری خارج از تصویر است")
	}
	points := tools.MarkPoints(mark)
	cropped := image.NewRGBA(image.Rect(0, 0, w, h))
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			mx, my := x0+dx, y0+dy
			if insideMark(mark, points, b, mx, my) {
				r, g, bl, a := img.At(ib.Min.X+mx, ib.Min.Y+my).RGBA()
				cropped.SetRGBA(dx, dy, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), uint8(a >> 8)})
			} else {
				cropped.SetRGBA(dx, dy, bg)
			}
		}
	}
	tw, th := w, h
	if w > maxCropDimension || h > maxCropDimension {
		if w > h {
			tw = maxCropDimension
			th = int(math.Round(float64(h) / float64(w) * maxCropDimension))
		} else {
			th = maxCropDimension
			tw = int(math.Round(float64(w) / float64(h) * maxCropDimension))
		}
		if tw < 1 {
			tw = 1
		}
		if th < 1 {
			th = 1
		}
	}
	if tw != w || th != h {
		dst := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.CatmullRom.Scale(dst, dst.Bounds(), cropped, cropped.Bounds(), draw.Over, nil)
		cropped = dst
	}
	return cropped, nil
}

func insideMark(mark map[string]any, points []tools.Point, b tools.Bounds, x, y int) bool {
	t, _ := mark["type"].(string)
	switch t {
	case "ellipse":
		cx := float64(b.X) + float64(b.Width)/2
		cy := float64(b.Y) + float64(b.Height)/2
		rx, ry := float64(b.Width)/2, float64(b.Height)/2
		if rx <= 0 || ry <= 0 {
			return false
		}
		dx := (float64(x) - cx) / rx
		dy := (float64(y) - cy) / ry
		return dx*dx+dy*dy <= 1
	case "polygon", "freehand":
		if mark["shapeType"] == "magic-wand" || len(points) >= 3 {
			return pointInPolygon(points, x, y)
		}
		return true
	default:
		return true // rect
	}
}

func pointInPolygon(poly []tools.Point, x, y int) bool {
	inside := false
	n := len(poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if ((yi > y) != (yj > y)) &&
			(float64(x) < float64(xj-xi)*float64(y-yi)/float64(yj-yi)+1e-9+float64(xi)) {
			inside = !inside
		}
	}
	return inside
}

// EncodeJPEGDataURL خروجی base64 هم‌فرمت با canvas.toDataURL کلاینت.
func EncodeJPEGDataURL(img image.Image, quality int) (string, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return "", fmt.Errorf("کدگذاری JPEG: %w", err)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// Invert معکوس‌سازی RGB سمت سرور (جایگزین invertImage در api.js).
func Invert(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			out.SetRGBA(x, y, color.RGBA{255 - uint8(r>>8), 255 - uint8(g>>8), 255 - uint8(bl>>8), uint8(a >> 8)})
		}
	}
	return out
}

// InvertDataURL برای retry با تصویر معکوس در Run.
func InvertDataURL(dataURL string) (string, error) {
	idx := strings.Index(dataURL, "base64,")
	if idx < 0 {
		return "", fmt.Errorf("data URL نامعتبر است")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[idx+len("base64,"):])
	if err != nil {
		return "", err
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	return EncodeJPEGDataURL(Invert(img), 85)
}

// ParseHexColor مثل hexToRgb کلاینت؛ #rgb و #rrggbb.
func ParseHexColor(s string, def color.RGBA) color.RGBA {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return def
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return def
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}