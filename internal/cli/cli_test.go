package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mlxpress/internal/engine"
	"mlxpress/internal/testenv"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// Route only Hugging Face API calls to local fixtures. No tokens or external
// network access are needed.
func stubHub(t *testing.T, respond func(*http.Request) (int, string)) {
	t.Helper()
	t.Setenv("HF_HOME", t.TempDir())
	t.Setenv("HF_TOKEN", "fixture")
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "huggingface.co" || req.Header.Get("Authorization") != "Bearer fixture" {
			t.Fatalf("unexpected request to %s or missing token", req.URL)
		}
		status, body := respond(req)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
}

// Exercise successful command dispatch and its JSON wire format.
func runJSON(t *testing.T, args ...string) string {
	t.Helper()
	var output bytes.Buffer
	command{stdout: &output}.run(append([]string{"--json"}, args...), "test")
	return output.String()
}

func TestStatusCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			t.Errorf("unexpected status probe: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
	plist := testenv.WithPlist(t, strings.Replace(testenv.Plist, "9000", port, 1))
	config := testenv.WithOpenCode(t, "")
	hub := testenv.NewHub(t)
	t.Setenv("MLXPRESS_UV", hub.Dir+"/missing-uv")
	fakeLaunchctl(t, true)

	var got map[string]any
	if err := json.Unmarshal([]byte(runJSON(t, "status")), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"version": "test", "server_up": true, "server_loaded": true, "server_url": server.URL,
		"default_model": testenv.Dotted, "setup_ready": false, "hub_dir": hub.Dir,
		"opencode_config": config, "plist_path": plist,
	} {
		if got[key] != want {
			t.Errorf("status[%q] = %v, want %v", key, got[key], want)
		}
	}
	var text bytes.Buffer
	command{stdout: &text}.run([]string{"status"}, "test")
	if !strings.Contains(text.String(), "running ("+server.URL+")") || !strings.Contains(text.String(), testenv.Dotted) {
		t.Fatalf("unexpected status output %q", text.String())
	}
}

func TestLibraryCommands(t *testing.T) {
	testenv.WithPlist(t, "")
	testenv.WithOpenCode(t, "")
	h := testenv.NewHub(t)
	h.Repo(testenv.Dotted, map[string]string{"config.json": "{}", "model.safetensors": "abc"})
	for _, tc := range []struct {
		command    string
		registered bool
	}{
		{"add", true}, {"add", true}, {"rm", false}, {"remove", false},
	} {
		if got := runJSON(t, tc.command, testenv.Dotted); !strings.Contains(got, `"ok":true`) {
			t.Fatal(got)
		}
		var rows []listJSON
		raw := runJSON(t, "list")
		if err := json.Unmarshal([]byte(raw), &rows); err != nil || len(rows) != 1 ||
			rows[0].ID != testenv.Dotted || rows[0].InOpenCode != tc.registered || rows[0].Partial || rows[0].ServerDefault {
			t.Fatalf("%s: %s", tc.command, raw)
		}
	}
	runJSON(t, "add", testenv.Dotted)
	runJSON(t, "delete", testenv.Dotted)
	if got := runJSON(t, "ls"); strings.TrimSpace(got) != "[]" || engine.Registered()[testenv.Dotted] {
		t.Fatalf("deletion left a cache or config entry: %s", got)
	}
}

func TestDiscoveryCommands(t *testing.T) {
	testenv.WithPlist(t, "")
	testenv.WithOpenCode(t, "")
	h := testenv.NewHub(t)
	h.Repo("org/chat", map[string]string{"config.json": `{"model_type":"local"}`})
	stubHub(t, func(req *http.Request) (int, string) {
		q := req.URL.Query()
		switch req.URL.Path {
		case "/api/models":
			if q.Get("search") != "a+b 4bit" || q.Get("filter") != "mlx" {
				t.Fatalf("bad query %s", req.URL)
			}
			return 200, `[{"id":"org/speech","pipeline_tag":"automatic-speech-recognition"},{"id":"org/chat","pipeline_tag":"text-generation","gated":"auto"}]`
		case "/api/models/org/chat":
			if q.Get("blobs") != "true" {
				t.Fatal("missing sizes")
			}
			return 200, `{"siblings":[{"size":7},{"size":12}]}`
		default:
			return 403, "access denied"
		}
	})
	raw := runJSON(t, "search", "a+b", "4bit")
	var results []searchJSON
	if err := json.Unmarshal([]byte(raw), &results); err != nil || len(results) != 1 ||
		results[0].ID != "org/chat" || !results[0].Local || !results[0].Partial || !results[0].Gated {
		t.Fatal(raw)
	}
	raw = runJSON(t, "info", "org/chat")
	var info infoJSON
	if err := json.Unmarshal([]byte(raw), &info); err != nil || info.Size != 19 ||
		info.Files != 2 || info.ModelType != "local" || !info.Partial || info.ServerDefault {
		t.Fatal(raw)
	}
}

func TestPullEvents(t *testing.T) {
	h := testenv.FakeHF(t, "exit 0")
	testenv.WithOpenCode(t, "")
	h.Repo(testenv.Dotted, map[string]string{"config.json": "{}", "model.safetensors": "abc"})
	stubHub(t, func(*http.Request) (int, string) {
		return 200, `{"siblings":[{"size":5}]}`
	})
	for _, register := range []bool{false, true} {
		args := []string{"pull", testenv.Dotted}
		if !register {
			args = append(args, "--no-register")
		}
		lines := strings.Split(strings.TrimSpace(runJSON(t, args...)), "\n")
		if len(lines) != 2 {
			t.Fatalf("unexpected event stream %q", lines)
		}
		for i, event := range []string{"start", "done"} {
			var got pullEvent
			if err := json.Unmarshal([]byte(lines[i]), &got); err != nil || got.Event != event ||
				got.ID != testenv.Dotted || got.Total != 5 || got.Done != 5 {
				t.Fatal(lines[i])
			}
		}
		if engine.Registered()[testenv.Dotted] != register {
			t.Fatalf("registration mismatch for %v", args)
		}
	}
}

func TestHTTPError(t *testing.T) {
	stubHub(t, func(*http.Request) (int, string) { return 429, strings.Repeat("z", 500) })
	if _, err := engine.SearchModels("", false); err == nil || err.Error() != "HTTP 429: "+strings.Repeat("z", 300) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestOutputModePerInvocation(t *testing.T) {
	var output bytes.Buffer
	cmd := command{stdout: &output}
	cmd.run([]string{"version", "--json"}, "1.2.3")
	cmd.run([]string{"version"}, "1.2.3")
	if got := output.String(); got != "{\"version\":\"1.2.3\"}\nmlxpress 1.2.3\n" {
		t.Fatalf("unexpected version output %q", got)
	}
}
