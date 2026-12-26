package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"garage-console/cli/internal/client"
)

// The object key comes from the bucket: it must not choose where the file lands, nor overwrite anything.
func TestSaveStaysInDirAndKeepsExistingFiles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("new")) }))
	defer srv.Close()
	api, err := client.New(srv.URL, "t")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "passwd"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := save(context.Background(), api, "b", "../../etc/passwd", dir, &transfer{}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"passwd": "old", "passwd (1)": "new"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, %v", name, got, err)
		}
	}
	if err := save(context.Background(), api, "b", "a/..", dir, &transfer{}); err == nil {
		t.Fatal("accepted '..' as a file name")
	}
}
