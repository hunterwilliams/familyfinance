package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeKey(t *testing.T) {
	assert.Equal(t, "sk-abc", NormalizeKey("  sk-abc \n"))
	assert.Equal(t, "sk-abc", NormalizeKey(`"sk-abc"`))
	assert.Equal(t, "sk-abc", NormalizeKey("Bearer sk-abc"))
	assert.Equal(t, "xai-abc", NormalizeKey("bearer xai-abc"))
}

func TestBaseURLAndModel(t *testing.T) {
	assert.Equal(t, "https://api.openai.com/v1", BaseURLForKey("sk-proj-abc", ""))
	assert.Equal(t, "https://openrouter.ai/api/v1", BaseURLForKey("sk-or-v1-abc", ""))
	assert.Equal(t, "https://api.x.ai/v1", BaseURLForKey("xai-abc", ""))
	assert.Equal(t, "http://localhost:4000/v1", BaseURLForKey("sk-abc", "http://localhost:4000/v1/"))
	assert.Equal(t, DefaultModelID, DefaultModel("sk-abc", ""))
	assert.Equal(t, "gpt-4o", DefaultModelID)
	assert.Equal(t, "openai/gpt-4o", DefaultModel("sk-or-v1-abc", "gpt-4o"))
	assert.Equal(t, "anthropic/claude-sonnet-4", DefaultModel("sk-or-v1-abc", "anthropic/claude-sonnet-4"))
	assert.Equal(t, "grok-2-vision-1212", DefaultModel("xai-abc", "gpt-4o"))
	assert.Equal(t, "grok-4", DefaultModel("xai-abc", "grok-4"))
}

func TestValidateInvalidKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided","code":"invalid_api_key"}}`))
	}))
	defer srv.Close()

	c := NewWithBase("sk-bad", "gpt-4o", srv.URL)
	err := c.Validate(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid API key")
}

func TestValidateOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/models", r.URL.Path)
		assert.Equal(t, "Bearer sk-good", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	c := NewWithBase(" sk-good ", "gpt-4o", srv.URL)
	require.NoError(t, c.Validate(context.Background()))
}

func TestCheckModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/models", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[{"id":"openai/gpt-4o"},{"id":"anthropic/claude-sonnet-4"}]}`))
	}))
	defer srv.Close()

	ok := NewWithBase("sk-or-v1-abc", "gpt-4o", srv.URL)
	require.NoError(t, ok.CheckModel(context.Background()))

	missing := NewWithBase("sk-or-v1-abc", "not-a-model", srv.URL)
	err := missing.CheckModel(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not-a-model")
}

func TestCompleteWithTools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"tool_calls":[{"function":{"name":"add_expense","arguments":"{\"amount_thb\":878,\"description\":\"groceries\"}"}}]}}]}`))
	}))
	defer srv.Close()

	c := NewWithBase("sk-test", "gpt-4o", srv.URL)
	in, err := c.CompleteWithTools(context.Background(), "coffee run 878 groceries", ToolHints{HasAmount: true})
	require.NoError(t, err)
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 878.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
	assert.True(t, in.IsJoint)
}

func TestIntentFromTool(t *testing.T) {
	in := IntentFromTool("query_spend", `{"month":"2026-12"}`)
	assert.Equal(t, "query_spend", in.Kind)
	assert.Equal(t, "2026-12", in.Month)
}

func TestCompleteWithToolsFallsBackToJSON(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"tools not supported"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"kind\":\"query_nanny_hours\",\"caregiver\":\"Pooja\"}"}}]}`))
	}))
	defer srv.Close()
	c := NewWithBase("sk-test", "gpt-4o", srv.URL)
	in, err := c.CompleteWithTools(context.Background(), "how many hours has pooja worked", ToolHints{Question: true})
	require.NoError(t, err)
	assert.Equal(t, "query_nanny_hours", in.Kind)
	assert.Equal(t, "Pooja", in.Caregiver)
	assert.Equal(t, 2, n)
}

func TestCompleteWithToolsNoCallFallsBackJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello"}}]}`))
	}))
	defer srv.Close()
	c := NewWithBase("sk-test", "gpt-4o", srv.URL)
	in, err := c.CompleteWithTools(context.Background(), "asdf", ToolHints{})
	require.NoError(t, err)
	assert.Equal(t, "other", in.Kind)
}

func TestToolSystemPromptIncludesToday(t *testing.T) {
	now := time.Date(2026, 12, 5, 15, 0, 0, 0, time.FixedZone("UTC+7", 7*3600))
	p := toolSystemPrompt(ToolHints{Now: now})
	assert.Contains(t, p, "Today is 2026-12-05")
	assert.Contains(t, p, "This month is 2026-12")
	assert.Contains(t, p, "Last month is 2026-11")
	assert.Contains(t, p, "Never invent a year like 2023")
}

func TestToolSystemPromptPendingFollowup(t *testing.T) {
	p := toolSystemPrompt(ToolHints{
		PendingExpense: true,
		PendingKind:    "expense",
		PendingSummary: "฿878.00 groceries, currently family checking",
		PayOptions:     "family_checking; personal/me",
		Now:            time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC),
	})
	assert.Contains(t, p, "follow-up")
	assert.Contains(t, p, "฿878.00 groceries")
	assert.Contains(t, p, "personal/me")
	assert.Contains(t, p, "amend_funding")
}
