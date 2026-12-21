package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store keeps the one snapshot of the game. Load returns nil when there is none.
type Store interface {
	Save(Snapshot) error
	Load() (*Snapshot, error)
	String() string
}

// fileStore is the default for a run on one machine.
type fileStore struct{ path string }

func (f fileStore) String() string { return "file " + f.path }

func (f fileStore) Save(s Snapshot) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil { // holds vehicle tokens
		return err
	}
	return os.Rename(tmp, f.path)
}

func (f fileStore) Load() (*Snapshot, error) {
	b, err := os.ReadFile(f.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// firestoreStore keeps the snapshot as one document, games/current, over the
// Firestore REST API, with the referee's access token (googleToken).
type firestoreStore struct {
	project string
}

func (f *firestoreStore) String() string { return "firestore " + f.project + " games/current" }

func (f *firestoreStore) url() string {
	return "https://firestore.googleapis.com/v1/projects/" + f.project + "/databases/(default)/documents/games/current"
}

var storeHTTP = &http.Client{Timeout: 10 * time.Second}

func (f *firestoreStore) do(method string, body []byte) (int, []byte, error) {
	req, _ := http.NewRequest(method, f.url(), bytes.NewReader(body))
	t, user, err := googleToken.get(context.Background())
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t)
	if user {
		req.Header.Set("X-Goog-User-Project", f.project) // user credentials need a quota project
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := storeHTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, raw, nil
}

// accessTokens is the referee's own OAuth access token, shared by the Firestore
// snapshot and the Cloud Run reads (runread.go). On Cloud Run it comes from the
// metadata server and is kept until a minute before it expires; on a laptop set
// GOOGLE_OAUTH_ACCESS_TOKEN (gcloud auth print-access-token), and user is true.
type accessTokens struct {
	base   string // metadata server (metadataBase, idtoken.go)
	client *http.Client
	mu     sync.Mutex
	tok    string
	exp    time.Time
}

var googleToken = &accessTokens{base: metadataBase(), client: storeHTTP}

func (a *accessTokens) get(ctx context.Context) (tok string, user bool, err error) {
	if t := os.Getenv("GOOGLE_OAUTH_ACCESS_TOKEN"); t != "" {
		return t, true, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tok != "" && time.Now().Before(a.exp) {
		return a.tok, false, nil
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", a.base+"/computeMetadata/v1/instance/service-accounts/default/token", nil)
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("no GOOGLE_OAUTH_ACCESS_TOKEN and no metadata server: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.AccessToken == "" {
		return "", false, fmt.Errorf("metadata server gave no token (HTTP %d)", resp.StatusCode)
	}
	a.tok, a.exp = out.AccessToken, time.Now().Add(time.Duration(out.ExpiresIn-60)*time.Second)
	return a.tok, false, nil
}

func (f *firestoreStore) Save(s Snapshot) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	doc, _ := json.Marshal(map[string]any{"fields": map[string]any{
		"data":  map[string]string{"stringValue": string(data)},
		"saved": map[string]string{"timestampValue": s.Saved.UTC().Format(time.RFC3339)},
	}})
	code, raw, err := f.do("PATCH", doc)
	if err != nil {
		return err
	}
	if code != 200 {
		return fmt.Errorf("firestore save: HTTP %d: %.200s", code, raw)
	}
	return nil
}

func (f *firestoreStore) Load() (*Snapshot, error) {
	code, raw, err := f.do("GET", nil)
	if err != nil {
		return nil, err
	}
	if code == 404 {
		return nil, nil
	}
	if code != 200 {
		return nil, fmt.Errorf("firestore load: HTTP %d: %.200s", code, raw)
	}
	var doc struct {
		Fields struct {
			Data struct {
				StringValue string `json:"stringValue"`
			} `json:"data"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal([]byte(doc.Fields.Data.StringValue), &s); err != nil {
		return nil, err
	}
	return &s, nil
}
