package main

import (
	"bytes"
	"crypto/sha256"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLandingEmbeddedAndServed(t *testing.T) {
	data, err := panelFS.ReadFile("panel/landing.html")
	if err != nil {
		t.Fatalf("embedded landing: %v", err)
	}
	for _, marker := range []string{
		`id="funcoes"`, `id="pipeline"`, `id="injecao"`, `id="painel"`,
		`feito por <span>Bytezim</span>`, `data-watermark="Bytezim"`,
		`name="author" content="Bytezim"`, `id="roleInfo"`,
	} {
		if !bytes.Contains(data, []byte(marker)) {
			t.Errorf("landing lost marker %q", marker)
		}
	}

	rec := httptest.NewRecorder()
	serveStatic("landing.html", "text/html; charset=utf-8")(rec, httptest.NewRequest("GET", "/landing", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /landing = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ByteRat") || !strings.Contains(rec.Body.String(), `id="final"`) {
		t.Fatal("served landing is not the product page")
	}
}

// The public copy at the repository root and the canonical panel copy must not
// drift; the root is a symlink so editing either path keeps both current.
func TestLandingCopyStaysInSync(t *testing.T) {
	root, err := os.ReadFile("../landing.html")
	if err != nil {
		t.Skip("root landing.html not available")
	}
	canonical, err := os.ReadFile("panel/landing.html")
	if err != nil {
		t.Fatalf("canonical landing: %v", err)
	}
	if sha256.Sum256(root) != sha256.Sum256(canonical) {
		t.Fatal("landing.html diverged from server/panel/landing.html; update both")
	}
}
