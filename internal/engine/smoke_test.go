package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mlxpress/internal/testenv"
)

func TestModelSmoke(t *testing.T) {
	const chat = `{"choices":[{"message":{"content":" ready ","reasoning":"internal"}}]}`
	const tool = `{"choices":[{"message":{"tool_calls":[{"function":{"name":"get_weather","arguments":"{}"}}]}}]}`
	for _, tc := range []struct {
		name, chat, tool, problem string
		chatOK, toolOK            bool
	}{
		{"success", chat, tool, "", true, true},
		{"empty reply", `{"choices":[{"message":{}}]}`, tool, "empty reply", false, true},
		{"reasoning leak", `{"choices":[{"message":{"content":"<think>secret"}}]}`, tool, "leaked", false, true},
		{"missing tool", chat, chat, "did not produce", true, false},
		{"chat error", `{"error":"out of memory"}`, "", "out of memory", false, false},
		{"tool error", chat, `{"choices":[]}`, "tool call:", true, false},
		{"bad response", "malformed", "", "chat: HTTP", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" && r.URL.Path == "/v1/models" {
					return
				}
				if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				var body struct {
					Model string
					Tools []struct{ Function struct{ Name string } }
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != testenv.Dotted {
					t.Errorf("model = %q, decode error = %v", body.Model, err)
				}
				if len(body.Tools) == 0 {
					_, _ = w.Write([]byte(tc.chat))
					return
				}
				if body.Tools[0].Function.Name != "get_weather" {
					t.Errorf("unexpected tool: %+v", body.Tools)
				}
				_, _ = w.Write([]byte(tc.tool))
			}))
			defer srv.Close()
			port := strings.TrimPrefix(srv.URL, "http://127.0.0.1:")
			testenv.WithPlist(t, "<string>--port</string><string>"+port+"</string>")
			got := TestModel(testenv.Dotted)
			if got.ID != testenv.Dotted || got.ChatOK != tc.chatOK || got.ToolOK != tc.toolOK ||
				got.OK != (tc.problem == "") || !strings.Contains(got.Error, tc.problem) {
				t.Fatalf("unexpected result %+v", got)
			}
			if got.OK && (got.Reply != "ready" || !got.Reasoning || got.Error != "") {
				t.Errorf("bad success payload %+v", got)
			}
		})
	}
}
