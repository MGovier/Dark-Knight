package geo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContains(t *testing.T) {
	dir := t.TempDir()
	v4 := filepath.Join(dir, "v4.zone")
	v6 := filepath.Join(dir, "v6.zone")
	os.WriteFile(v4, []byte("# comment\n2.24.0.0/13\n\n81.0.0.0/16\n"), 0o644)
	os.WriteFile(v6, []byte("2001:0630:0000:0000:0000:0000:0000:0000/32\n"), 0o644)

	a, err := LoadFiles(v4, v6)
	if err != nil {
		t.Fatal(err)
	}
	if a.Len() != 3 {
		t.Fatalf("Len = %d, want 3", a.Len())
	}

	cases := map[string]bool{
		"2.25.1.1":          true,
		"81.0.200.3":        true,
		"::ffff:81.0.200.3": true,
		"2001:630::1":       true,
		"8.8.8.8":           false,
		"2001:4860::8888":   false,
		"127.0.0.1":         false,
		"::1":               false,
		"192.168.1.10":      false,
		"not-an-ip":         false,
		"":                  false,
	}
	for ip, want := range cases {
		if got := a.Contains(ip); got != want {
			t.Errorf("Contains(%q) = %v, want %v", ip, got, want)
		}
	}
}

func TestLoadFiles_Errors(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadFiles(filepath.Join(dir, "missing")); err == nil {
		t.Error("expected error for missing file")
	}
	bad := filepath.Join(dir, "bad")
	os.WriteFile(bad, []byte("nonsense\n"), 0o644)
	if _, err := LoadFiles(bad); err == nil {
		t.Error("expected error for bad prefix")
	}
	empty := filepath.Join(dir, "empty")
	os.WriteFile(empty, []byte("\n"), 0o644)
	if _, err := LoadFiles(empty); err == nil {
		t.Error("expected error for empty list")
	}
}
