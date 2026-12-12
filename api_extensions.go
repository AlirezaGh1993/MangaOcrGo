package main

import (
	"encoding/json"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"mangaserver/internal/config"
	"mangaserver/internal/ocr"
	"mangaserver/internal/paths"
	"mangaserver/internal/render"
	"mangaserver/internal/tools"
)

// registerExtraRoutes از main() فراخوانی می‌شود.
func registerExtraRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/ocr", method(http.MethodPost, apiOCR))
	mux.HandleFunc("/api/tools/parse-translation", method(http.MethodPost, apiParseTranslation))
	mux.HandleFunc("/api/export/html", method(http.MethodPost, apiExportHTML))
}

// apiOCR خط لولهٔ کامل OCR سمت سرور: برش ماسک‌دار → LM Studio → پاک‌سازی → retry معکوس.
func apiOCR(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	var req struct {
		ProjectID  string         `json:"project_id"`
		ImageName  string         `json:"image_name"`
		Mark       map[string]any `json:"mark"`
		Background string         `json:"background"`
	}
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	exeDir, _ := paths.ExeDir()
	imgPath, ok := paths.SafeJoin(paths.ProjectsDir(exeDir), req.ProjectID, "images", filepath.Base(req.ImageName))
	if !ok || !fileExists(imgPath) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "تصویر یافت نشد."})
		return
	}
	img, err := tools.GetCachedImage(imgPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg := config.Load(exeDir)
	endpoint, _ := cfg["lmStudioUrl"].(string)
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "http://localhost:1234/v1"
	}
	temp := 0.0
	if v, ok := cfg["ocrTemperature"].(float64); ok {
		temp = v
	}
	lang, dir := "auto", "auto"
	if jp, ok2 := paths.SafeJoin(paths.ProjectsDir(exeDir), req.ProjectID, req.ProjectID+".json"); ok2 {
		if b, err := os.ReadFile(jp); err == nil {
			var proj map[string]any
			if json.Unmarshal(b, &proj) == nil {
				if v, _ := proj["ocrLanguage"].(string); v != "" {
					lang = v
				}
				if v, _ := proj["ocrDirection"].(string); v != "" {
					dir = v
				}
			}
		}
	}
	bgHex := req.Background
	if bgHex == "" {
		bgHex, _ = req.Mark["backgroundColor"].(string)
	}
	bg := ocr.ParseHexColor(bgHex, color.RGBA{255, 255, 255, 255})
	cropped, err := ocr.CropMark(img, req.Mark, bg)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dataURL, err := ocr.EncodeJPEGDataURL(cropped, 85)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	res, err := ocr.Run(ocr.Request{
		Endpoint:     endpoint,
		Temperature:  temp,
		Language:     lang,
		Direction:    dir,
		ImageDataURL: dataURL,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func apiParseTranslation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tools.ParseTranslation(req.Text)})
}

func apiExportHTML(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		ProjectID    string `json:"project_id"`
		ShowOriginal bool   `json:"show_original"`
		Filename     string `json:"filename"`
	}
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	exeDir, _ := paths.ExeDir()
	jp, ok := paths.SafeJoin(paths.ProjectsDir(exeDir), req.ProjectID, req.ProjectID+".json")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "پروژه یافت نشد."})
		return
	}
	b, err := os.ReadFile(jp)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "پروژه یافت نشد."})
		return
	}
	var proj map[string]any
	if json.Unmarshal(b, &proj) != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "فایل پروژه خراب است."})
		return
	}
	imagesDir, ok := paths.SafeJoin(paths.ProjectsDir(exeDir), req.ProjectID, "images")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "مسیر تصاویر نامعتبر است."})
		return
	}
	cfg := config.Load(exeDir)
	fontsCfg, _ := cfg["fonts"].(map[string]any)
	if fontsCfg == nil {
		fontsCfg = map[string]any{}
	}
	html, err := render.BuildHTML(proj, fontsCfg, imagesDir, paths.FontsDir(exeDir), req.ShowOriginal)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	exportDir, _ := cfg["exportPath"].(string)
	exportDir = strings.TrimSpace(exportDir)
	if exportDir == "" {
		exportDir = paths.ExportsDir(exeDir)
	}
	_ = os.MkdirAll(exportDir, 0o755)

	filename := strings.TrimSpace(req.Filename)
	if filename == "" {
		pn, _ := proj["projectName"].(string)
		pn = strings.Join(strings.Fields(pn), "_")
		if pn == "" {
			pn = "manga_project"
		}
		filename = pn + ".html"
	}
	resolved := uniqueName(exportDir, filename)
	fullPath := filepath.Join(exportDir, resolved)
	if err := os.WriteFile(fullPath, []byte(html), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "success",
		"saved_path": fullPath,
		"filename":   resolved,
	})
}