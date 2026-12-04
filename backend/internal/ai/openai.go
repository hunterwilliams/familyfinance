package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
)

type Client struct {
	APIKey  string
	Model   string
	BaseURL string
	HTTP    *http.Client
}

func New(apiKey, model string) *Client {
	return NewWithBase(apiKey, model, "")
}

func NewWithBase(apiKey, model, baseURL string) *Client {
	apiKey = NormalizeKey(apiKey)
	if baseURL == "" {
		baseURL = BaseURLForKey(apiKey, "")
	}
	return &Client{
		APIKey:  apiKey,
		Model:   DefaultModel(apiKey, model),
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

func NormalizeKey(key string) string {
	key = strings.TrimSpace(key)
	key = strings.Trim(key, `"'`)
	key = strings.TrimSpace(key)
	if len(key) >= 7 && strings.EqualFold(key[:7], "bearer ") {
		key = strings.TrimSpace(key[7:])
	}
	return key
}

func isOpenRouterKey(key string) bool {
	return strings.HasPrefix(NormalizeKey(key), "sk-or-")
}

func isXAIKey(key string) bool {
	return strings.HasPrefix(NormalizeKey(key), "xai-")
}

func BaseURLForKey(key, override string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimRight(strings.TrimSpace(override), "/")
	}
	switch {
	case isOpenRouterKey(key):
		return "https://openrouter.ai/api/v1"
	case isXAIKey(key):
		return "https://api.x.ai/v1"
	default:
		return "https://api.openai.com/v1"
	}
}

// DefaultModelID is the built-in model when none is configured.
const DefaultModelID = "gpt-4o"

func DefaultModel(key, model string) string {
	model = strings.TrimSpace(model)
	switch {
	case isOpenRouterKey(key):
		if model == "" || model == DefaultModelID {
			return "openai/" + DefaultModelID
		}
		if model == "gpt-4o-mini" {
			return "openai/gpt-4o-mini"
		}
		return model
	case isXAIKey(key):
		if model == "" || model == DefaultModelID {
			return "grok-2-vision-1212"
		}
		return model
	default:
		if model == "" {
			return DefaultModelID
		}
		return model
	}
}

type Intent struct {
	Kind        string  `json:"kind"`
	AmountTHB   float64 `json:"amount_thb"`
	Description string  `json:"description"`
	IsJoint     bool    `json:"is_joint"`
	IsSplit     bool    `json:"is_split"`
	PaidFrom    string  `json:"paid_from"`
	Date        string  `json:"date"`
	Caregiver   string  `json:"caregiver"`
	StartTime   string  `json:"start_time"`
	EndTime     string  `json:"end_time"`
	Hours       float64 `json:"hours"`
	Scope       string  `json:"scope"`
	Month       string  `json:"month"`
}

type ReceiptFields struct {
	AmountTHB     float64  `json:"amount_thb"`
	Date          string   `json:"date"`
	Merchant      string   `json:"merchant"`
	AccountHolder string   `json:"account_holder"`
	NamesVisible  []string `json:"names_visible"`
}

func (c *Client) CompleteWithTools(ctx context.Context, text string, hints ToolHints) (Intent, error) {
	res, err := c.complete(ctx, []map[string]any{
		{"role": "system", "content": toolSystemPrompt(hints)},
		{"role": "user", "content": text},
	}, BotTools())
	if err != nil {
		return c.parseIntentJSON(ctx, text, hints)
	}
	if res.ToolName != "" {
		return IntentFromTool(res.ToolName, res.ToolArgs), nil
	}
	if in, ok := intentFromJSON(res.Content, text); ok {
		return in, nil
	}
	return c.parseIntentJSON(ctx, text, hints)
}

func (c *Client) parseIntentJSON(ctx context.Context, text string, hints ToolHints) (Intent, error) {
	raw, err := c.chat(ctx, []map[string]any{
		{"role": "system", "content": toolSystemPrompt(hints) + "\nReturn JSON only with kind and fields. kind is one of add_expense, amend_funding, query_nanny_hours, query_contributions, query_spend, query_recent_expenses, query_balance, query_pay_options, query_savings, contribute, set_pay_default, nanny_hours, nanny_holiday, nanny_worked_holiday, help, other. For add_expense set amount_thb and description. For query_nanny_hours set caregiver. For amend_funding set paid_from (me means personal). Omit date/month for this month."},
		{"role": "user", "content": toolSystemPrompt(hints) + "\nMessage: " + text},
	})
	if err != nil {
		return Intent{}, err
	}
	if in, ok := intentFromJSON(raw, text); ok {
		return in, nil
	}
	return Intent{Kind: "other", Description: text}, nil
}

func intentFromJSON(raw, fallback string) (Intent, bool) {
	s := extractJSON(raw)
	if s == "" || !strings.Contains(s, "{") {
		return Intent{}, false
	}
	var in Intent
	if err := json.Unmarshal([]byte(s), &in); err != nil || strings.TrimSpace(in.Kind) == "" {
		return Intent{}, false
	}
	if in.Kind == "add_expense" && !in.IsSplit {
		in.IsJoint = true
	}
	if fallback != "" && in.Description == "" {
		in.Description = fallback
	}
	return in, true
}

func (c *Client) ParseReceiptImage(ctx context.Context, imageBase64, mime string, memberHint string) (ReceiptFields, error) {
	if mime == "" {
		mime = "image/jpeg"
	}
	dataURL := fmt.Sprintf("data:%s;base64,%s", mime, imageBase64)
	hint := "Household members (match account holder to these if the printed name is clearly one of them; still return the printed text): " + memberHint
	if strings.TrimSpace(memberHint) == "" {
		hint = "Capture the account or cardholder name if shown."
	}
	today := tz.Today()
	raw, err := c.chat(ctx, []map[string]any{
		{"role": "system", "content": "Extract receipt or bank slip data. Today is " + today + " (Asia/Bangkok). If the slip has no year or an implausible year, use " + today + ". Return JSON only: amount_thb (number), date (YYYY-MM-DD or empty), merchant (string), account_holder (account/cardholder name as printed in English or Thai; empty if none; never use the merchant), names_visible (array of person names printed on the slip)."},
		{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": "Read this receipt or payment screenshot. Today is " + today + ". " + hint},
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": dataURL}},
		}},
	})
	if err != nil {
		return ReceiptFields{}, err
	}
	var f ReceiptFields
	if err := json.Unmarshal([]byte(extractJSON(raw)), &f); err != nil {
		return ReceiptFields{}, fmt.Errorf("could not understand that receipt photo. Try a clearer JPEG or retake the picture")
	}
	return f, nil
}

func (c *Client) Validate(ctx context.Context) error {
	_, err := c.ListModels(ctx)
	return err
}

func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	if c.APIKey == "" {
		return nil, fmt.Errorf("API key is not set")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach AI API: %w", err)
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return nil, apiError(res.StatusCode, payload)
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return nil, fmt.Errorf("could not parse models list")
	}
	ids := make([]string, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

func (c *Client) CheckModel(ctx context.Context) error {
	ids, err := c.ListModels(ctx)
	if err != nil {
		return err
	}
	if modelListed(ids, c.Model) {
		return nil
	}
	if len(ids) == 0 {
		return fmt.Errorf("API key works, but the provider returned no models")
	}
	return fmt.Errorf("model %s is not available with this key", c.Model)
}

func modelListed(ids []string, model string) bool {
	want := strings.ToLower(strings.TrimSpace(model))
	if want == "" {
		return false
	}
	for _, id := range ids {
		got := strings.ToLower(id)
		if got == want || strings.HasSuffix(got, "/"+want) || strings.HasSuffix(want, "/"+got) {
			return true
		}
	}
	return false
}

type chatResult struct {
	Content  string
	ToolName string
	ToolArgs string
}

func (c *Client) chat(ctx context.Context, messages []map[string]any) (string, error) {
	res, err := c.complete(ctx, messages, nil)
	if err != nil {
		return "", err
	}
	return res.Content, nil
}

func (c *Client) complete(ctx context.Context, messages []map[string]any, tools []map[string]any) (chatResult, error) {
	if c.APIKey == "" {
		return chatResult{}, fmt.Errorf("API key is not set")
	}
	body := map[string]any{
		"model":       c.Model,
		"messages":    messages,
		"temperature": 0,
	}
	if len(tools) > 0 {
		body["tools"] = tools
		body["tool_choice"] = "auto"
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return chatResult{}, err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return chatResult{}, err
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return chatResult{}, apiError(res.StatusCode, payload)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return chatResult{}, err
	}
	if len(parsed.Choices) == 0 {
		return chatResult{}, fmt.Errorf("openai: empty response")
	}
	msg := parsed.Choices[0].Message
	out := chatResult{Content: msg.Content}
	if len(msg.ToolCalls) > 0 {
		out.ToolName = msg.ToolCalls[0].Function.Name
		out.ToolArgs = msg.ToolCalls[0].Function.Arguments
	}
	return out, nil
}

func apiError(status int, payload []byte) error {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
			Code    any    `json:"code"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	_ = json.Unmarshal(payload, &parsed)
	msg := strings.TrimSpace(parsed.Error.Message)
	code := strings.ToLower(fmt.Sprint(parsed.Error.Code))
	lower := strings.ToLower(msg)
	if status == 401 || strings.Contains(code, "invalid_api") || strings.Contains(lower, "incorrect api key") || strings.Contains(lower, "invalid api key") {
		return fmt.Errorf("invalid API key — use OpenRouter (sk-or-...), OpenAI (sk-...), or xAI (xai-...)")
	}
	if msg != "" {
		return fmt.Errorf("openai: %s", msg)
	}
	trim := strings.TrimSpace(string(payload))
	if trim == "" {
		return fmt.Errorf("openai: HTTP %d", status)
	}
	return fmt.Errorf("openai: %s", trim)
}

func (c *Client) setAuth(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if strings.Contains(c.BaseURL, "openrouter.ai") {
		req.Header.Set("HTTP-Referer", "https://github.com/hunterwilliams/familyfinance")
		req.Header.Set("X-Title", "Family Finance")
	}
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "{"); i >= 0 {
		if j := strings.LastIndex(s, "}"); j > i {
			return s[i : j+1]
		}
	}
	return s
}
