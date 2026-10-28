//go:build dev

package devtest

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const recommendationPrompt = `请严格按顺序完成：
1. 调用 get_watch_history 查看我的观影记录；
2. 调用 search_videos 搜索“银翼杀手2049”；
3. 调用 search_videos 搜索“敦刻尔克”；
4. 调用 search_videos 搜索“西部世界”；
5. 调用 search_videos 搜索“幽灵公主”；
6. 只根据工具返回的数据，推荐我现在最适合继续或开始看的一部，并说明理由。`

func TestAgentRecommendation(t *testing.T) {
	if !devConfig.agentEnabled {
		t.Skip("E2E_AGENT=0")
	}
	if !devConfig.aiConfigured {
		t.Skip("AI_API_KEY 未配置")
	}

	client, _ := loginTestUser(t, devConfig)

	response := client.post("/api/agent/chats", nil)
	expectStatus(t, response, http.StatusOK)
	var created struct {
		ID string `json:"id"`
	}
	response.decode(t, &created)
	if created.ID == "" {
		t.Fatal("empty chat id")
	}

	response = client.post("/api/agent/chats/"+created.ID+"/messages", map[string]any{
		"content":  recommendationPrompt,
		"parentId": nil,
	})
	expectStatus(t, response, http.StatusOK)
	recommendation, done := parseSSE(t, response.body)
	if !done {
		t.Fatalf("agent stream ended without done: %s", response.body)
	}
	if strings.TrimSpace(recommendation) == "" {
		t.Fatalf("agent returned no recommendation: %s", response.body)
	}

	results := loadToolResults(t, created.ID)
	historyText, historyCalled := results["get_watch_history"]
	searchTexts, searchCalled := results["search_videos"]
	if !historyCalled || len(historyText) == 0 {
		t.Fatalf("get_watch_history was not called; tools=%v", toolNames(results))
	}
	if !searchCalled || len(searchTexts) < 4 {
		t.Fatalf("search_videos was not called; tools=%v", toolNames(results))
	}

	var history struct {
		Watching      []map[string]any `json:"watching"`
		Finished      []map[string]any `json:"finished"`
		BarelyWatched []map[string]any `json:"barelyWatched"`
	}
	decodeJSONText(t, historyText[0], &history)
	if len(history.Watching)+len(history.Finished)+len(history.BarelyWatched) == 0 {
		t.Fatalf("history tool returned no data: %s", historyText[0])
	}

	var searchHitCount int
	for _, text := range searchTexts {
		var hits []map[string]any
		decodeJSONText(t, text, &hits)
		if len(hits) == 0 {
			t.Fatalf("search_videos returned empty data: %s", text)
		}
		searchHitCount += len(hits)
	}
	if searchHitCount == 0 {
		t.Fatalf("search_videos returned no data: %v", searchTexts)
	}

	response = client.get("/api/agent/chats/" + created.ID)
	expectStatus(t, response, http.StatusOK)
	var messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	response.decode(t, &messages)
	var persisted strings.Builder
	for _, message := range messages {
		if message.Role == "assistant" {
			persisted.WriteString(message.Content)
		}
	}
	if persisted.String() != recommendation {
		t.Fatalf("recommendation was not persisted: %s", response.body)
	}

	t.Logf("Agent 推荐结果：\n%s", recommendation)
	t.Logf("保留对话 chatId=%s，可用账号 %s 登录后手动查看", created.ID, devConfig.username)
}

func parseSSE(t *testing.T, body []byte) (string, bool) {
	t.Helper()
	var content strings.Builder
	var done bool
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			done = true
			continue
		}
		var event struct {
			Content string `json:"content"`
			Error   string `json:"error"`
			Done    bool   `json:"done"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatalf("decode SSE %q: %v", line, err)
		}
		if event.Error != "" {
			t.Fatalf("agent error: %s", event.Error)
		}
		content.WriteString(event.Content)
		done = done || event.Done
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return content.String(), done
}

func loadToolResults(t *testing.T, chatID string) map[string][]string {
	t.Helper()
	rows, err := database.Query(`
		SELECT payload
		FROM chat_messages
		WHERE chat_id = ? AND deleted_at IS NULL
		ORDER BY id
	`, chatID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	results := make(map[string][]string)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var message struct {
			Role     string `json:"role"`
			ToolName string `json:"toolName"`
			Content  []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatalf("decode chat payload %s: %v", raw, err)
		}
		if message.Role != "toolResult" {
			continue
		}
		for _, content := range message.Content {
			if content.Type == "text" {
				results[message.ToolName] = append(results[message.ToolName], content.Text)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return results
}

func toolNames(results map[string][]string) []string {
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	return names
}
