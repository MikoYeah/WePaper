package importer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// VisionConfig configures any OpenAI-compatible multimodal Vision LLM
// (OpenAI GPT-4o, Gemini OpenAI-compat, Qwen-VL, DeepSeek, local Ollama, etc.).
type VisionConfig struct {
	APIURL string
	APIKey string
	Model  string
}

type ocrPromptResponse struct {
	Title    string       `json:"title"`
	Subtitle string       `json:"subtitle"`
	Items    []ParsedItem `json:"items"`
}

// ExtractPaperFromImages calls an OpenAI-compatible Vision chat/completions endpoint
// to extract structured exam questions (with LaTeX math and Markdown tables) from exam photos.
func ExtractPaperFromImages(ctx context.Context, cfg VisionConfig, images [][]byte, mimes []string) (*ParsedPaper, error) {
	if strings.TrimSpace(cfg.APIURL) == "" || strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.New("未配置 AI 视觉识题 API（请在「设置 → AI 识题 / OCR」中填写 API 地址与密钥）")
	}
	if len(images) == 0 {
		return nil, errors.New("请至少上传一张试卷图片")
	}
	modelName := strings.TrimSpace(cfg.Model)
	if modelName == "" {
		modelName = "gpt-4o-mini"
	}

	contentParts := []map[string]any{
		{
			"type": "text",
			"text": `你是中国中高考专业试卷录入引擎。请精准识别图片中的所有试题，严格输出纯 JSON（不要输出 markdown 代码块包裹，不要任何解释文字），格式如下：
{
  "title": "试卷标题（如 理科综合能力测试）",
  "subtitle": "副标题（如 河南省 2017 年普通高等学校招生全国统一考试）",
  "items": [
    {
      "section": "大题名称（如 一、选择题）",
      "type": "single | multiple | true_false | fill | short",
      "score": 6,
      "content": "题干文本（数学/物理/化学公式严格用 $...$ LaTeX 表示；表格用 Markdown 表格表示；填空空位用 ____ 表示）",
      "options": ["选项A内容（不含A.前缀）", "选项B内容", "选项C内容", "选项D内容"],
      "answer": "参考答案（若图中无答案则留空）",
      "analysis": "解析（可选）",
      "difficulty": 3,
      "tags": ["科目"]
    }
  ]
}`,
		},
	}

	for i, img := range images {
		mime := "image/jpeg"
		if i < len(mimes) && mimes[i] != "" {
			mime = mimes[i]
		}
		dataURI := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(img)
		contentParts = append(contentParts, map[string]any{
			"type":      "image_url",
			"image_url": map[string]any{"url": dataURI},
		})
	}

	reqBody := map[string]any{
		"model":       modelName,
		"temperature": 0.1,
		"messages": []map[string]any{
			{"role": "user", "content": contentParts},
		},
	}
	bodyBytes, _ := json.Marshal(reqBody)

	endpoint := strings.TrimRight(strings.TrimSpace(cfg.APIURL), "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.APIKey))

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("调用视觉识题接口失败: %w", err)
	}
	defer resp.Body.Close()

	respRaw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("视觉接口返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(respRaw)))
	}

	var apiResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respRaw, &apiResp); err != nil || len(apiResp.Choices) == 0 {
		return nil, errors.New("视觉接口返回格式无法解析")
	}

	rawText := strings.TrimSpace(apiResp.Choices[0].Message.Content)
	// Strip optional ```json ... ``` fences
	if idx := strings.Index(rawText, "{"); idx >= 0 {
		if end := strings.LastIndex(rawText, "}"); end > idx {
			rawText = rawText[idx : end+1]
		}
	}

	var parsed ocrPromptResponse
	if err := json.Unmarshal([]byte(rawText), &parsed); err != nil {
		// Fallback: feed raw OCR text to our regex text parser!
		fallback, err2 := ParseFile("AI识图试卷.txt", []byte(apiResp.Choices[0].Message.Content))
		if err2 != nil {
			return nil, fmt.Errorf("JSON 解析失败且文本回退失败: %w", err)
		}
		return fallback, nil
	}

	out := &ParsedPaper{
		Title:    parsed.Title,
		Subtitle: parsed.Subtitle,
		Duration: 120,
		PageSize: "8K",
		Items:    parsed.Items,
	}
	if out.Title == "" {
		out.Title = "AI 拍照识别试卷"
	}
	for i := range out.Items {
		if out.Items[i].Type == "" {
			if len(out.Items[i].Options) >= 2 {
				out.Items[i].Type = "single"
			} else {
				out.Items[i].Type = "short"
			}
		}
		if out.Items[i].Score <= 0 {
			if out.Items[i].Type == "short" {
				out.Items[i].Score = 10
			} else {
				out.Items[i].Score = 5
			}
		}
		if out.Items[i].Section == "" {
			out.Items[i].Section = "一、试题"
		}
		if out.Items[i].Difficulty < 1 || out.Items[i].Difficulty > 5 {
			out.Items[i].Difficulty = 3
		}
	}
	return out, nil
}
