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

func DefaultModel(key, model string) string {
	model = strings.TrimSpace(model)
	switch {
	case isOpenRouterKey(key):
		if model == "" || model == "gpt-4o" {
			return "openai/gpt-4o"
		}
		if model == "gpt-4o-mini" {
			return "openai/gpt-4o-mini"
		}
		return model
	case isXAIKey(key):
		if model == "" || model == "gpt-4o" {
			return "grok-2-vision-1212"
		}
		return model
	default:
		if model == "" {
			return "gpt-4o"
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

func (c *Client) ParseIntent(ctx context.Context, text string, extraContext string) (Intent, error) {
	prompt := `You extract household finance intents from English messages.
Every expense is a family household expense unless they explicitly ask to split the bill between people.
Return JSON only with fields:
kind: one of add_expense, set_pay_default, contribute, nanny_hours, nanny_holiday, nanny_worked_holiday, query_nanny_hours, query_contributions, query_spend, query_recent_expenses, query_balance, query_savings, confirm, cancel, help, other
amount_thb: number
description: string
is_split: true only if they want to split between members (owes me half, 50/50, her share). otherwise false
is_joint: true unless is_split is true
paid_from: empty to use the sender's saved default; or family_checking (joint/family/SCB family account); family_credit (KTC / family credit); personal (I paid / my card)
For set_pay_default: paid_from must be family_checking or personal (their new default for future expenses)
date: YYYY-MM-DD if a specific day is mentioned (tomorrow/tmrw = next calendar day in Asia/Bangkok); empty if none (today for writes)
month: YYYY-MM only for queries when they name a month; else empty (current month). Never put YYYY-MM in date.
caregiver: nanny name if relevant; use the known name when the message says nanny; empty for all nannies on a query
start_time, end_time: HH:MM 24h
hours: number if mentioned
scope: me or all (only for query_contributions)

Questions vs writes (this distinction is required):
- Logging (writes): they report an amount they just spent, even if they say "spent". "I spent 500 on groceries", "spend 878 on groceries", "spent 350 on 7-Eleven" → add_expense with amount_thb and description. Never query_spend if they include an amount and what it was for.
- Follow-up with no amount after an expense: "paid from hunter scb", "from family checking" — set paid_from (personal if they name a person; family_checking for family/joint/SCB with no person). The Go bot applies this to the pending expense.
- Asking (queries): no new purchase amount. "what's the spend this month", "how much did we spend", "extra hours for Nok this month", "what are my contributions / what do I need to add", "family checking balance", "savings goals", "recent expenses".

query_nanny_hours: extra hours already logged (do not create hours). caregiver empty if they ask about all nannies or do not name one.
query_contributions: remaining vs paid. scope=me for my/I/what do I need to add; scope=all for everyone / who still owes.
query_spend: family/joint household spend total for the month (not a new expense).
query_recent_expenses: last few family/joint expenses (not a new expense).
query_balance: family SCB / checking effective balance.
query_savings: savings goals progress.

For contribute: they paid their household contribution. amount_thb is the amount. paid_from personal or debt/credit → treat as paid via debt (set paid_from to personal); family/cash/SCB → family_checking. date YYYY-MM-DD if a month is mentioned, else empty (current month). If they only ask what they owe or what to add, use query_contributions not contribute.

For nanny_hours extra pay only (not the usual shift):
- come early at a time: start_time = arrival, leave end_time empty
- stay late until a time: end_time = leave time, leave start_time empty
- an explicit extra range: set both start_time and end_time

For nanny_holiday: they take a usual work day off (personal day off). Set caregiver and date only. Paid Thai government holidays do not create hours owed.
For nanny_worked_holiday: they work on a paid government holiday and should be paid the usual shift as extra. Set caregiver and date.

`
	if strings.TrimSpace(extraContext) != "" {
		prompt += extraContext + "\n\n"
	}
	prompt += "Message: " + text

	raw, err := c.chat(ctx, []map[string]any{
		{"role": "system", "content": "Return JSON only."},
		{"role": "user", "content": prompt},
	})
	if err != nil {
		return Intent{}, err
	}
	var in Intent
	if err := json.Unmarshal([]byte(extractJSON(raw)), &in); err != nil {
		return Intent{Kind: "other", Description: text}, nil
	}
	return in, nil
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
	raw, err := c.chat(ctx, []map[string]any{
		{"role": "system", "content": "Extract receipt or bank slip data. Return JSON only: amount_thb (number), date (YYYY-MM-DD or empty), merchant (string), account_holder (account/cardholder name as printed in English or Thai; empty if none; never use the merchant), names_visible (array of person names printed on the slip)."},
		{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": "Read this receipt or payment screenshot. " + hint},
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

func (c *Client) chat(ctx context.Context, messages []map[string]any) (string, error) {
	if c.APIKey == "" {
		return "", fmt.Errorf("API key is not set")
	}
	body := map[string]any{
		"model":       c.Model,
		"messages":    messages,
		"temperature": 0,
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	c.setAuth(req)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return "", apiError(res.StatusCode, payload)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("openai: empty response")
	}
	return parsed.Choices[0].Message.Content, nil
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
