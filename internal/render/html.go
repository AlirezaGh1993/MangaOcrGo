package render

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"mangaserver/internal/tools"
)

var rtlRe = regexp.MustCompile(`[\x{0600}-\x{06FF}\x{0750}-\x{077F}\x{08A0}-\x{08FF}\x{FB50}-\x{FDFF}\x{FE70}-\x{FEFF}]`)
var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// BuildHTML پورت سمت سرورِ exportToHtml — تصاویر و فونت‌ها به‌صورت base64 از دیسک
// جاسازی می‌شوند (فیکس باگ قدیمی: ارجاع /api/font/file/... در HTML آفلاین کار نمی‌کرد).
func BuildHTML(project map[string]any, fontsCfg map[string]any, imagesDir, fontsDir string, showOriginal bool) (string, error) {
	projectName, _ := project["projectName"].(string)
	if strings.TrimSpace(projectName) == "" {
		projectName = "manga_project"
	}
	var sb strings.Builder

	fontsCss := ""
	for i := 0; i <= 5; i++ {
		info, ok := fontsCfg[strconv.Itoa(i)].(map[string]any)
		if !ok {
			continue
		}
		fn, _ := info["filename"].(string)
		if fn == "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(fontsDir, filepath.Base(fn)))
		if err != nil {
			continue
		}
		fontsCss += fmt.Sprintf("@font-face { font-family: 'UserFont_%d'; src: url('data:%s;base64,%s'); font-weight: normal; font-style: normal; }\n",
			i, fontMime(filepath.Ext(fn)), base64.StdEncoding.EncodeToString(b))
	}

	sb.WriteString("<!DOCTYPE html>\n<html lang=\"fa\" dir=\"rtl\">\n<head>\n<meta charset=\"UTF-8\">\n")
	sb.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0\">\n")
	sb.WriteString("<title>" + htmlEscaper.Replace(projectName) + "</title>\n<style>\n")
	sb.WriteString(fontsCss)
	sb.WriteString("body { margin: 0; background: #222; font-family: Tahoma, sans-serif; }\n")
	sb.WriteString(".page-container { position: relative; width: 100vw; margin: 0 auto 20px auto; display: block; }\n")
	sb.WriteString(".page-container img { width: 100%; display: block; }\n")
	sb.WriteString(".marking-bg { position: absolute; box-sizing: border-box; }\n")
	sb.WriteString(".marking-text { position: absolute; box-sizing: border-box; display: flex; align-items: center; justify-content: center; text-align: center; white-space: pre-wrap; line-height: 1.4; }\n")
	sb.WriteString("</style>\n</head>\n<body>\n")

	meta, _ := project["imagesMeta"].([]any)
	markings, _ := project["markings"].([]any)

	for _, mi := range meta {
		m, ok := mi.(map[string]any)
		if !ok {
			continue
		}
		name := strVal(m, "name")
		if name == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(imagesDir, filepath.Base(name)))
		if err != nil {
			continue
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			continue
		}
		imgW, imgH := cfg.Width, cfg.Height
		sb.WriteString("<div class=\"page-container\">\n<img src=\"data:" + imageMime(filepath.Ext(name)) +
			";base64," + base64.StdEncoding.EncodeToString(raw) + "\" alt=\"" + htmlEscaper.Replace(name) + "\">\n")

		for _, mk := range markings {
			mark, ok := mk.(map[string]any)
			if !ok || strVal(mark, "imageName") != name {
				continue
			}
			orig := strVal(mark, "originalText")
			trans := strVal(mark, "translatedText")
			if orig == "" && trans == "" {
				continue
			}
			active := orig
			if !showOriginal {
				active = trans
			}
			bounds := tools.MarkBounds(mark)
			if bounds.Width <= 0 || bounds.Height <= 0 {
				continue
			}
			safe := tools.SafeBoundsForMark(mark)

			containerStyle := fmt.Sprintf("left: %g%%; top: %g%%; width: %g%%; height: %g%%;",
				float64(bounds.X)/float64(imgW)*100, float64(bounds.Y)/float64(imgH)*100,
				float64(bounds.Width)/float64(imgW)*100, float64(bounds.Height)/float64(imgH)*100)

			markType := strVal(mark, "type")
			shapeType := strVal(mark, "shapeType")
			clip := ""
			if markType == "ellipse" {
				clip = "clip-path: ellipse(50% 50% at 50% 50%); border-radius: 50%;"
			} else if markType == "polygon" || markType == "freehand" || shapeType == "magic-wand" {
				pts := tools.MarkPoints(mark)
				if len(pts) > 0 {
					parts := make([]string, 0, len(pts))
					for _, p := range pts {
						rx := float64(p.X-bounds.X) / float64(bounds.Width) * 100
						ry := float64(p.Y-bounds.Y) / float64(bounds.Height) * 100
						parts = append(parts, fmt.Sprintf("%g%% %g%%", rx, ry))
					}
					clip = "clip-path: polygon(" + strings.Join(parts, ",") + ");"
				}
			}

			bgMode := strVal(mark, "bgMode")
			if bgMode == "" {
				if blurred, _ := mark["isBlurred"].(bool); blurred {
					bgMode = "blur"
				} else {
					bgMode = "none"
				}
			}
			bgColor := strVal(mark, "backgroundColor")
			bgStyle := ""
			switch bgMode {
			case "cloud":
				r, g, b := hexRGB(orDefault(bgColor, "#ffffff"))
				bgStyle = fmt.Sprintf("background: radial-gradient(circle at center, rgba(%d,%d,%d,1) 0%%, rgba(%d,%d,%d,1) 60%%, rgba(%d,%d,%d,0.4) 100%%); %s",
					r, g, b, r, g, b, r, g, b, clip)
			case "blur":
				bgStyle = "background-color: rgba(255,255,255,0.4); backdrop-filter: blur(5px); -webkit-backdrop-filter: blur(5px); " + clip
			default:
				bgStyle = "background-color: " + orDefault(bgColor, "transparent") + "; " + clip
			}

			widthScale := floatVal(mark["textWidthScale"], 1.0)
			finalSafeWidth := float64(safe.Width) * widthScale
			textRelX := float64(safe.X - bounds.X)
			textRelY := float64(safe.Y - bounds.Y)
			centeredLeft := textRelX - (finalSafeWidth-float64(safe.Width))/2
			textLeftPct := centeredLeft / float64(bounds.Width) * 100
			textTopPct := textRelY / float64(bounds.Height) * 100
			textWidthPct := finalSafeWidth / float64(bounds.Width) * 100
			textHeightPct := float64(safe.Height) / float64(bounds.Height) * 100

			fontIndex := int(floatVal(mark["fontIndex"], 0))
			family := "Tahoma"
			if fontIndex >= 0 && fontIndex <= 5 {
				if _, ok := fontsCfg[strconv.Itoa(fontIndex)].(map[string]any); ok {
					family = fmt.Sprintf("UserFont_%d", fontIndex)
				}
			}
			writingMode := ""
			if v, _ := mark["isVerticalWriting"].(bool); v {
				writingMode = "writing-mode: vertical-rl;"
			}

			textColor := orDefault(strVal(mark, "textColor"), "#000000")
			strokeScale := floatVal(mark["strokeWidthScale"], 1.0)
			textStroke := ""
			if strokeScale > 0 {
				em := math.Min(0.04*strokeScale, 0.22)
				strokeColor := strokeColorFor(textColor)
				offsets := ringOffsets(1)
				parts := make([]string, 0, len(offsets))
				for _, o := range offsets {
					parts = append(parts, fmt.Sprintf("%.3fem %.3fem 0 %s", o[0]*em, o[1]*em, strokeColor))
				}
				textStroke = "text-shadow: " + strings.Join(parts, ", ") + "; -webkit-text-stroke: 0;"
			}

			fontSize := int(floatVal(mark["fontSize"], 16))
			if fontSize <= 0 {
				fontSize = 16
			}
			fontSizeVw := float64(fontSize) / float64(imgW) * 100
			dirStyle := "direction: ltr;"
			if rtlRe.MatchString(active) {
				dirStyle = "direction: rtl;"
			}
			rotation := floatVal(mark["rotation"], 0)

			textStyle := fmt.Sprintf(`
                    left: %g%%; top: %g%%; width: %g%%; height: %g%%;
                    font-family: '%s', Tahoma; color: %s; font-weight: normal;
                    font-size: %gvw; transform: rotate(%gdeg);
                    %s %s %s
                `, textLeftPct, textTopPct, textWidthPct, textHeightPct,
				family, textColor, fontSizeVw, rotation, dirStyle, writingMode, textStroke)

			sb.WriteString("<div class=\"marking-bg\" style=\"" + containerStyle + " " + bgStyle + "\"></div>\n")
			sb.WriteString("<div class=\"marking-text\" style=\"" + textStyle + "\">" + htmlEscaper.Replace(active) + "</div>\n")
		}
		sb.WriteString("</div>\n")
	}
	sb.WriteString("</body>\n</html>")
	return sb.String(), nil
}

// ringOffsets پورت getStrokeOffsets از utils.js (هندسهٔ یکسان استروک).
func ringOffsets(r float64) [][2]float64 {
	if r <= 0 {
		return nil
	}
	if r < 0.5 {
		r = 0.5
	}
	steps := 8
	if r >= 1.2 {
		steps = 12
	}
	if r >= 2.5 {
		steps = 16
	}
	dirs := make([][2]float64, 0, steps+8)
	for i := 0; i < steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		dirs = append(dirs, [2]float64{math.Cos(a) * r, math.Sin(a) * r})
	}
	if r >= 1.8 {
		r2 := r * 0.55
		for i := 0; i < 8; i++ {
			a := 2 * math.Pi * float64(i) / 8
			dirs = append(dirs, [2]float64{math.Cos(a) * r2, math.Sin(a) * r2})
		}
	}
	return dirs
}

func strokeColorFor(textColor string) string {
	r, g, b := hexRGB(textColor)
	lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255
	if lum > 0.5 {
		return "#000000"
	}
	return "#FFFFFF"
}

func hexRGB(s string) (int, int, int) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 255, 255, 255
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 255, 255, 255
	}
	return int(v >> 16), int((v >> 8) & 0xFF), int(v & 0xFF)
}

func strVal(m map[string]any, k string) string { s, _ := m[k].(string); return s }

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func floatVal(v any, def float64) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	}
	return def
}

func imageMime(ext string) string {
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	default:
		return "image/jpeg"
	}
}

func fontMime(ext string) string {
	switch strings.ToLower(ext) {
	case ".otf":
		return "font/otf"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	default:
		return "font/ttf"
	}
}