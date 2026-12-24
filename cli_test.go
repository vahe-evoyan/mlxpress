package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	prev := httpClient
	t.Cleanup(func() { httpClient = prev })
	httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "huggingface.co" || req.Header.Get("Authorization") != "Bearer fixture" {
			t.Fatalf("unexpected request to %s or missing token", req.URL)
		}
		status, body := respond(req)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

// Exercise successful command dispatch and its JSON wire format.
func runJSON(t *testing.T, args ...string) string {
	t.Helper()
	output, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	stdout, argv, mode := os.Stdout, os.Args, jsonOut
	defer func() {
		os.Stdout, os.Args, jsonOut = stdout, argv, mode
	}()
	os.Stdout = output
	os.Args = append([]string{"mlxpress", "--json"}, args...)
	main()
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	return readFile(t, output.Name())
}

func TestLibraryCommands(t *testing.T) {
	withPlist(t, "")
	withOpenCode(t, "")
	h := newHub(t)
	h.repo(dotted, map[string]string{"config.json": "{}", "model.safetensors": "abc"})
	for _, tc := range []struct {
		command    string
		registered bool
	}{
		{"add", true}, {"add", true}, {"rm", false}, {"remove", false},
	} {
		if got := runJSON(t, tc.command, dotted); !strings.Contains(got, `"ok":true`) {
			t.Fatal(got)
		}
		var rows []listJSON
		raw := runJSON(t, "list")
		if err := json.Unmarshal([]byte(raw), &rows); err != nil || len(rows) != 1 ||
			rows[0].ID != dotted || rows[0].InOpenCode != tc.registered || rows[0].Partial {
			t.Fatalf("%s: %s", tc.command, raw)
		}
	}
	runJSON(t, "add", dotted)
	runJSON(t, "delete", dotted)
	if got := runJSON(t, "ls"); strings.TrimSpace(got) != "[]" || ocRegistered()[dotted] {
		t.Fatalf("deletion left a cache or config entry: %s", got)
	}
}

func TestDiscoveryCommands(t *testing.T) {
	withPlist(t, "")
	withOpenCode(t, "")
	h := newHub(t)
	h.repo("org/chat", map[string]string{"config.json": `{"model_type":"local"}`})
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
		info.Files != 2 || info.ModelType != "local" || !info.Partial {
		t.Fatal(raw)
	}
}

func TestPullEvents(t *testing.T) {
	fakeHF(t, "exit 0")
	withOpenCode(t, "")
	h := fakeHub{t, hubDir()}
	h.repo(dotted, map[string]string{"config.json": "{}", "model.safetensors": "abc"})
	stubHub(t, func(*http.Request) (int, string) {
		return 200, `{"siblings":[{"size":5}]}`
	})
	for _, register := range []bool{false, true} {
		args := []string{"pull", dotted}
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
				got.ID != dotted || got.Total != 5 || got.Done != 5 {
				t.Fatal(lines[i])
			}
		}
		if ocRegistered()[dotted] != register {
			t.Fatalf("registration mismatch for %v", args)
		}
	}
}

func TestTokenPrecedenceAndHTTPError(t *testing.T) {
	stubHub(t, func(*http.Request) (int, string) { return 429, strings.Repeat("z", 500) })
	if _, err := searchModels("", false); err == nil || err.Error() != "HTTP 429: "+strings.Repeat("z", 300) {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hfHome(), "token"), []byte(" file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hfToken() != "fixture" {
		t.Fatal("environment token must take precedence")
	}
	t.Setenv("HF_TOKEN", "")
	if hfToken() != "file-token" {
		t.Fatal("missing trimmed file token")
	}
}
