package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"pixelbeam/internal/library"
)

func setup(t *testing.T, pin string) (*httptest.Server, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "roms")
	os.MkdirAll(filepath.Join(root, "snes"), 0o755)
	os.WriteFile(filepath.Join(root, "snes", "Árvíz tűrő & co.sfc"), []byte("0123456789"), 0o644)
	os.WriteFile(filepath.Join(base, "secret"), []byte("secret"), 0o644)
	games, _ := library.Scan([]string{root}, library.Options{})
	s := New(Info{ID: "me", Name: "test"}, []string{root}, pin, nil)
	s.SetGames(games)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, root
}

const game = "snes/Árvíz tűrő & co.sfc"

func fileURL(ts *httptest.Server, endpoint, id, file string) string {
	return ts.URL + endpoint + "?" + url.Values{"game": {id}, "file": {file}}.Encode()
}

func get(t *testing.T, u string, header ...string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("GET", u, nil)
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Header
}

func TestEndpoints(t *testing.T) {
	ts, _ := setup(t, "")
	var info Info
	_, body, _ := get(t, ts.URL+"/api/info")
	if err := json.Unmarshal([]byte(body), &info); err != nil || info.Games != 1 || info.ID != "me" {
		t.Fatal(body, err)
	}
	var sys []SystemInfo
	_, body, _ = get(t, ts.URL+"/api/systems")
	if err := json.Unmarshal([]byte(body), &sys); err != nil || len(sys) != 1 || sys[0].System != "snes" || sys[0].TotalSize != 10 {
		t.Fatal(body, err)
	}
	var games []library.Game
	_, body, _ = get(t, ts.URL+"/api/library?system=snes")
	if err := json.Unmarshal([]byte(body), &games); err != nil || len(games) != 1 || games[0].ID != game {
		t.Fatal(body, err)
	}
	if _, body, _ = get(t, ts.URL+"/api/library?system=psx"); body != "[]\n" {
		t.Fatal(body)
	}

	u := fileURL(ts, "/api/file", game, "Árvíz tűrő & co.sfc")
	code, body, head := get(t, u)
	if code != 200 || body != "0123456789" || head.Get("ETag") == "" || head.Get("Content-Length") != "10" {
		t.Fatal(code, body, head)
	}
	if code, body, _ = get(t, u, "Range", "bytes=7-"); code != 206 || body != "789" {
		t.Fatal(code, body)
	}
	_, body, _ = get(t, fileURL(ts, "/api/hash", game, "Árvíz tűrő & co.sfc"))
	if body != `{"sha256":"84d89877f0d4041efb6bf91a16f0248f2fd573e6af05c19f96bedb9f882f7882"}`+"\n" {
		t.Fatal(body)
	}
}

func TestTraversal(t *testing.T) {
	ts, _ := setup(t, "")
	for _, name := range []string{"../../secret", "..", "/etc/passwd", `..\..\secret`, "a/../../secret"} {
		if code, body, _ := get(t, fileURL(ts, "/api/file", game, name)); code != 403 {
			t.Errorf("%q: %d %q", name, code, body)
		}
	}
	raw := ts.URL + "/api/file?game=" + url.QueryEscape(game) + "&file=%2e%2e%2f%2e%2e%2fsecret"
	if code, _, _ := get(t, raw); code != 403 {
		t.Error("encoded traversal", code)
	}
	for _, id := range []string{"snes/other.sfc", "../secret"} {
		if code, _, _ := get(t, fileURL(ts, "/api/file", id, "secret")); code != 404 {
			t.Error(id, code)
		}
	}
}

func TestSymlinkOutside(t *testing.T) {
	ts, root := setup(t, "")
	path := filepath.Join(root, "snes", "Árvíz tűrő & co.sfc")
	os.Remove(path)
	if err := os.Symlink(filepath.Join(filepath.Dir(root), "secret"), path); err != nil {
		t.Skip("cannot create symlinks:", err)
	}
	if code, body, _ := get(t, fileURL(ts, "/api/file", game, "Árvíz tűrő & co.sfc")); code != 403 {
		t.Fatal(code, body)
	}
}

func TestPin(t *testing.T) {
	ts, _ := setup(t, "1234")
	if code, _, _ := get(t, ts.URL+"/api/info"); code != 200 {
		t.Fatal("info", code)
	}
	if code, _, _ := get(t, ts.URL+"/api/systems"); code != 401 {
		t.Fatal("no pin", code)
	}
	if code, _, _ := get(t, ts.URL+"/api/systems", PinHeader, "1234"); code != 200 {
		t.Fatal("good pin", code)
	}
	for range maxBadPins {
		get(t, ts.URL+"/api/systems", PinHeader, "0000")
	}
	if code, _, _ := get(t, ts.URL+"/api/systems", PinHeader, "1234"); code != 429 {
		t.Fatal("not locked out", code)
	}
}
