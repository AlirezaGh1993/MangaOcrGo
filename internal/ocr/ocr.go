package ocr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Request ورودی خط لولهٔ OCR سمت سرور.
type Request struct {
	Endpoint     string
	Temperature  float64
	Language     string
	Direction    string
	ImageDataURL string
}

// Result همان شکل خروجی callLmStudioAPI کلاینت.
type Result struct {
	Text       string `json:"text"`
	IsVertical bool   `json:"is_vertical"`
}

var langHints = map[string]string{
	"japanese": "Japanese (hiragana, katakana, kanji)",
	"korean":   "Korean (Hangul)",
	"chinese":  "Chinese (hanzi)",
	"english":  "English",
	"hindi":    "Hindi (Devanagari)",
	"spanish":  "Spanish",
	"french":   "French",
	"russian":  "Russian (Cyrillic)",
	"auto":     "whatever language appears",
}

// Run پورت کامل callLmStudioAPI: retry، تایم‌اوت، fallback به reasoning_content،
// پاک‌سازی، تشخیص زباله و retry با تصویر معکوس — همه سمت سرور (بدون نیاز به CORS).
func Run(req Request) (Result, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(req.Endpoint), "/")
	if endpoint == "" {
		return Result{}, fmt.Errorf("آدرس سرور LM Studio تعیین نشده است.")
	}
	apiURL := endpoint + "/chat/completions"

	lang := req.Language
	if lang == "" {
		lang = "auto"
	}
	dir := req.Direction
	if dir == "" {
		dir = "auto"
	}
	isVertical := strings.HasPrefix(dir, "vertical")

	hint := langHints[lang]
	if hint == "" {
		hint = "whatever language appears"
	}
	directionHint := ""
	if strings.HasPrefix(dir, "vertical") {
		order := "columns right-to-left"
		if dir == "vertical-ltr" {
			order = "columns left-to-right"
		}
		directionHint = " Text is VERTICAL (" + order + ", top to bottom)."
	} else if strings.HasPrefix(dir, "horizontal") {
		order := "right-to-left"
		if dir == "horizontal-ltr" {
			order = "left-to-right"
		}
		directionHint = " Text is HORIZONTAL (" + order + ")."
	}

	systemPrompt := "You are an OCR engine for manga speech bubbles. " +
		"Your ONLY job is to copy every character visible in the image, exactly as written. " +
		"Rules:\n" +
		"1. Output ONLY the raw transcribed text. Nothing else.\n" +
		"2. Do NOT translate, explain, summarize, or add labels.\n" +
		"3. Do NOT use markdown, quotes, tags, or  blocks.\n" +
		"4. Keep original line breaks if text spans multiple lines.\n" +
		"5. If the image has no readable text, output a single empty response.\n" +
		"6. Language: " + hint + "." + directionHint

	perform := func(dataURL string) (string, error) {
		body := map[string]any{
			"messages": []any{
				map[string]any{"role": "system", "content": systemPrompt},
				map[string]any{"role": "user", "content": []any{
					map[string]any{"type": "text", "text": "OCR this image. Output only the text."},
					map[string]any{"type": "image_url", "image_url": map[string]any{"url": dataURL}},
				}},
			},
			"temperature":          req.Temperature,
			"max_tokens":           512,
			"stream":               false,
			"reasoning_effort":     "none",
			"enable_thinking":      false,
			"enableThinking":       false,
			"chat_template_kwargs": map[string]any{"enable_thinking": false},
			"top_p":                0.9,
			"top_k":                20,
			"repeat_penalty":       1.05,
		}
		payload, err := json.Marshal(body)
		if err != nil {
			return "", err
		}
		client := &http.Client{Timeout: 45 * time.Second}
		const maxRetries = 3
		var lastErr error
		for attempt := 1; attempt <= maxRetries; attempt++ {
			resp, err := client.Post(apiURL, "application/json", bytes.NewReader(payload))
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					return "", fmt.Errorf("درخواست به دلیل طولانی شدن زمان (Timeout) لغو شد.")
				}
				lastErr = err
				if attempt < maxRetries {
					time.Sleep(time.Duration(2*attempt) * time.Second)
					continue
				}
				break
			}
			data, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("خطای HTTP! وضعیت: %d", resp.StatusCode)
				if attempt < maxRetries {
					time.Sleep(time.Duration(2*attempt) * time.Second)
					continue
				}
				break
			}
			if resp.StatusCode >= 400 {
				var e struct {
					Error struct {
						Message string `json:"message"`
					} `json:"error"`
				}
				_ = json.Unmarshal(data, &e)
				if e.Error.Message != "" {
					return "", fmt.Errorf("%s", e.Error.Message)
				}
				return "", fmt.Errorf("خطای HTTP! وضعیت: %d", resp.StatusCode)
			}
			var parsed struct {
				Choices []struct {
					Message struct {
						Content          string `json:"content"`
						ReasoningContent string `json:"reasoning_content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(data, &parsed); err != nil {
				lastErr = err
				if attempt < maxRetries {
					time.Sleep(time.Duration(2*attempt) * time.Second)
					continue
				}
				break
			}
			content := ""
			if len(parsed.Choices) > 0 {
				content = parsed.Choices[0].Message.Content
				if strings.TrimSpace(content) == "" {
					content = parsed.Choices[0].Message.ReasoningContent
				}
			}
			return CleanOutput(content), nil
		}
		if lastErr != nil {
			return "", lastErr
		}
		return "", fmt.Errorf("خطای ناشناخته در ارتباط با سرور")
	}

	text, err := perform(req.ImageDataURL)
	if err != nil {
		return Result{}, err
	}
	if text == "" || IsRepetitiveGarbage(text) {
		if inv, err2 := InvertDataURL(req.ImageDataURL); err2 == nil {
			if t2, err3 := perform(inv); err3 == nil && t2 != "" && !IsRepetitiveGarbage(t2) {
				text = t2
			}
		}
	}
	return Result{Text: text, IsVertical: isVertical}, nil
}