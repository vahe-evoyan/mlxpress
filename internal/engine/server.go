package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const launchdLabel = "com.local.mlx-lm-server"

func plistPath() string {
	return filepath.Join(home(), "Library", "LaunchAgents", "com.local.mlx-lm-server.plist")
}

var modelArgRe = regexp.MustCompile(`<string>--model</string>\s*<string>([^<]+)</string>`)

func ServerDefaultModel() string { return plistArg("--model") }

func launchdTarget() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

func plistArg(flag string) string {
	b, err := os.ReadFile(plistPath())
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`<string>` + regexp.QuoteMeta(flag) + `</string>\s*<string>([^<]+)</string>`)
	if m := re.FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

// plistKey returns a top-level string value from the launchd plist.
func plistKey(key string) string {
	b, err := os.ReadFile(plistPath())
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<string>([^<]+)</string>`)
	if m := re.FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func ServerURL() string {
	host, port := plistArg("--host"), plistArg("--port")
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "8090"
	}
	return "http://" + host + ":" + port
}

func serverUp() bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(ServerURL() + "/v1/models")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func launchdLoaded() bool {
	return exec.Command("launchctl", "print", launchdTarget()+"/"+launchdLabel).Run() == nil
}

func launchctl(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return nil
}

func bootstrap() error {
	var err error
	for i := 0; i < 8; i++ { // bootout finishes asynchronously; retry briefly
		if err = launchctl("bootstrap", launchdTarget(), plistPath()); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

func ServerStart() error {
	if !fileExists(plistPath()) {
		return fmt.Errorf("no launchd agent at %s", plistPath())
	}
	if launchdLoaded() {
		return launchctl("kickstart", launchdTarget()+"/"+launchdLabel)
	}
	return bootstrap()
}

func ServerStop() error {
	if !launchdLoaded() {
		return nil
	}
	return launchctl("bootout", launchdTarget()+"/"+launchdLabel)
}

// ServerRestart reloads the plist (so argument changes apply) and starts it.
func ServerRestart() error {
	if launchdLoaded() {
		if err := ServerStop(); err != nil {
			return err
		}
	}
	return bootstrap()
}

// SetDefaultModel rewrites --model in the launchd plist and restarts.
func SetDefaultModel(id string) error {
	lm, ok := IsLocal(id)
	if !ok || lm.Partial {
		return fmt.Errorf("%s is not fully downloaded", id)
	}
	created, err := ensurePlist(id)
	if err != nil {
		return err
	}
	if created {
		return ServerRestart()
	}
	p := plistPath()
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	loc := modelArgRe.FindSubmatchIndex(b)
	if loc == nil {
		return fmt.Errorf("no --model argument in %s", p)
	}
	nb := append(append(append([]byte{}, b[:loc[2]]...), []byte(id)...), b[loc[3]:]...)
	_ = os.WriteFile(p+".bak", b, 0o644)
	if err := os.WriteFile(p, nb, 0o644); err != nil {
		return err
	}
	return ServerRestart()
}

// ensurePlist writes the launchd agent for mlx_lm.server on a Mac that has none
// yet, serving model on 127.0.0.1:8090. It reports whether it created the file;
// an existing plist is never touched here.
func ensurePlist(model string) (bool, error) {
	p := plistPath()
	if _, err := os.Stat(p); err == nil {
		return false, nil
	}
	server := uvToolBin("mlx_lm.server")
	if !isExecutable(server) {
		return false, fmt.Errorf("mlx_lm.server not found; run `mlxpress setup` first")
	}
	logPath := filepath.Join(home(), "Library", "Logs", "mlx-lm-server.log")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(p, []byte(fmt.Sprintf(plistTemplate, launchdLabel, xmlEsc(server), xmlEsc(model), xmlEsc(logPath), xmlEsc(logPath))), 0o644)
}

func xmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

const plistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>--model</string>
    <string>%s</string>
    <string>--host</string>
    <string>127.0.0.1</string>
    <string>--port</string>
    <string>8090</string>
    <string>--max-tokens</string>
    <string>8192</string>
    <string>--prompt-cache-size</string>
    <string>4</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>HF_HUB_OFFLINE</key>
    <string>1</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`

func mlxVersion() string {
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(mlxPython())), "lib", "python*", "site-packages", "mlx_lm-*.dist-info"))
	if len(m) == 0 {
		return ""
	}
	v := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(m[0]), "mlx_lm-"), ".dist-info")
	return v
}

// --- smoke test ---

type TestResult struct {
	ID        string  `json:"id"`
	OK        bool    `json:"ok"`
	ChatOK    bool    `json:"chat_ok"`
	ToolOK    bool    `json:"tool_ok"`
	Reply     string  `json:"reply"`
	Reasoning bool    `json:"reasoning"`
	Error     string  `json:"error,omitempty"`
	Seconds   float64 `json:"seconds"`
}

type chatResp struct {
	Error   any `json:"error"`
	Choices []struct {
		Message struct {
			Content   string `json:"content"`
			Reasoning string `json:"reasoning"`
			ToolCalls []struct {
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
}

func chat(body map[string]any) (*chatResp, error) {
	raw, _ := json.Marshal(body)
	c := &http.Client{Timeout: 10 * time.Minute} // first request loads the model
	resp, err := c.Post(ServerURL()+"/v1/chat/completions", "application/json", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r chatResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("HTTP %d: %v", resp.StatusCode, err)
	}
	if r.Error != nil {
		return nil, fmt.Errorf("server error: %v", r.Error)
	}
	if len(r.Choices) == 0 {
		return nil, fmt.Errorf("HTTP %d: no choices", resp.StatusCode)
	}
	return &r, nil
}

var leakMarkers = []string{"<|", "to=self", "<think>", "</think>"}

// TestModel sends a plain chat and a tool call through the server.
func TestModel(id string) (res TestResult) {
	res = TestResult{ID: id}
	start := time.Now()
	defer func() { res.Seconds = time.Since(start).Seconds() }()
	if !serverUp() {
		res.Error = "MLX server is not running"
		return res
	}
	r, err := chat(map[string]any{
		"model":      id,
		"messages":   []map[string]string{{"role": "user", "content": "Reply with just the word: ready"}},
		"max_tokens": 2048,
	})
	if err != nil {
		res.Error = "chat: " + err.Error()
		return res
	}
	m := r.Choices[0].Message
	res.Reply = strings.TrimSpace(m.Content)
	res.Reasoning = m.Reasoning != ""
	res.ChatOK = res.Reply != ""
	for _, mk := range leakMarkers {
		if strings.Contains(m.Content, mk) {
			res.ChatOK = false
			res.Error = "reasoning or special tokens leaked into the reply (" + mk + ")"
		}
	}
	if res.Reply == "" && res.Error == "" {
		res.Error = "empty reply (reasoning may have used all tokens)"
	}
	r, err = chat(map[string]any{
		"model":    id,
		"messages": []map[string]string{{"role": "user", "content": "What's the weather in Paris? Use the tool."}},
		"tools": []map[string]any{{
			"type": "function",
			"function": map[string]any{
				"name":        "get_weather",
				"description": "Get the current weather for a city",
				"parameters": map[string]any{
					"type":       "object",
					"properties": map[string]any{"city": map[string]string{"type": "string"}},
					"required":   []string{"city"},
				},
			},
		}},
		"max_tokens": 2048,
	})
	if err != nil {
		if res.Error == "" {
			res.Error = "tool call: " + err.Error()
		}
		return res
	}
	for _, tc := range r.Choices[0].Message.ToolCalls {
		if tc.Function.Name == "get_weather" {
			res.ToolOK = true
		}
	}
	if !res.ToolOK && res.Error == "" {
		res.Error = "model did not produce a get_weather tool call"
	}
	res.OK = res.ChatOK && res.ToolOK
	return res
}
