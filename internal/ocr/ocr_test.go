package ocr

import (
	"image"
	"image/color"
	"testing"
)

func TestCleanOutput(t *testing.T) {
	cases := []struct{ in, want string }{
		"<think>reasoning here</think>こんにちは世界", "こんにちは世界"},
		{"<jason>line one\nline two</jason>", "line one\nline two"},
		{"<json><text>inner</text></json>", "inner"},
		{"TASK: do something\nreal content", "real content"},
		{"Here is the extracted text from the image: What are you doing?", "What are you doing?"},
		{"<text>outer <text>nested</text> tail</text>", "outer nested tail"},
		{"actual line /json", "actual line"},
		{"Output: ROW ROW FIGHT THE POWER", "ROW ROW FIGHT THE POWER"},
		{"\"quoted bubble text\"", "quoted bubble text"},
		{"متن فارسی ساده بدون هیچ آلودگی", "متن فارسی ساده بدون هیچ آلودگی"},
		{"", ""},
	}
	for _, c := range cases {
		if got := CleanOutput(c.in); got != c.want {
			t.Errorf("CleanOutput(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsRepetitiveGarbage(t *testing.T) {
	long := ""
	for i := 0; i < 40; i++ {
		long += "哈"
	}
	if !IsRepetitiveGarbage(long) {
		t.Error("repeated chars should be garbage")
	}
	if IsRepetitiveGarbage("این یک متن طبیعی فارسی است که تکراری نیست و باید سالم بماند") {
		t.Error("natural Persian text must not be garbage")
	}
	if IsRepetitiveGarbage("") {
		t.Error("empty is not garbage")
	}
}

func whiteSquare(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{0, 0, 0, 255}
			if x >= 30 && x < 70 && y >= 30 && y < 70 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestCropMarkRect(t *testing.T) {
	mark := map[string]any{"type": "rect", "x": 30.0, "y": 30.0, "width": 40.0, "height": 40.0}
	out, err := CropMark(whiteSquare(100, 100), mark, color.RGBA{255, 0, 0, 255})
	if err != nil {
		t.Fatal(err)
	}
	b := out.Bounds()
	if b.Dx() != 40 || b.Dy() != 40 {
		t.Fatalf("crop size = %dx%d, want 40x40", b.Dx(), b.Dy())
	}
	r, g, bl, _ := out.At(20, 20).RGBA()
	if r>>8 != 255 || g>>8 != 255 || bl>>8 != 255 {
		t.Fatal("center of white square must stay white")
	}
}

func TestCropMarkDownscale(t *testing.T) {
	mark := map[string]any{"type": "rect", "x": 0.0, "y": 0.0, "width": 800.0, "height": 600.0}
	out, err := CropMark(whiteSquare(800, 600), mark, color.RGBA{255, 255, 255, 255})
	if err != nil {
		t.Fatal(err)
	}
	b := out.Bounds()
	if b.Dx() != 300 || b.Dy() != 225 {
		t.Fatalf("downscale = %dx%d, want 300x225", b.Dx(), b.Dy())
	}
}

func TestCropMarkPolygonMasksOutside(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	mark := map[string]any{
		"type": "polygon",
		"points": []any{
			map[string]any{"x": 10.0, "y": 10.0},
			map[string]any{"x": 90.0, "y": 10.0},
			map[string]any{"x": 50.0, "y": 90.0},
		},
	}
	bg := color.RGBA{255, 0, 0, 255}
	out, err := CropMark(img, mark, bg)
	if err != nil {
		t.Fatal(err)
	}
	// گوشهٔ بیرون مثلث باید رنگ پس‌زمینه بگیرد
	r, g, b, _ := out.At(2, 2).RGBA()
	if r>>8 != 255 || g>>8 != 0 || b>>8 != 0 {
		t.Fatalf("outside polygon must be masked to bg, got %d,%d,%d", r>>8, g>>8, b>>8)
	}
	// داخل مثلث سفید بماند
	r, g, b, _ = out.At(40, 20).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Fatal("inside polygon must keep original pixel")
	}
}

func TestParseHexColor(t *testing.T) {
	def := color.RGBA{1, 2, 3, 255}
	if got := ParseHexColor("#fff", def); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("#fff -> %+v", got)
	}
	if got := ParseHexColor("#1A2B3C", def); got != (color.RGBA{0x1A, 0x2B, 0x3C, 255}) {
		t.Fatalf("#1A2B3C -> %+v", got)
	}
	if got := ParseHexColor("bad", def); got != def {
		t.Fatal("invalid hex must return default")
	}
}

func TestInvertDataURLRoundtrip(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetRGBA(x, y, color.RGBA{10, 20, 30, 255})
		}
	}
	url, err := EncodeJPEGDataURL(img, 85)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := InvertDataURL(url)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv) == 0 || inv[:5] != "data:" {
		t.Fatal("inverted data URL malformed")
	}
}