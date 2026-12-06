//go:build e2e

package e2e

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestSiteDemoInChromium plays the product site's "try the board" demo, served
// as static files the way GitHub Pages serves docs/.
func TestSiteDemoInChromium(t *testing.T) {
	requireChromium(t)
	docs, err := filepath.Abs("../docs")
	check(t, err)
	server := httptest.NewServer(http.FileServer(http.Dir(docs)))
	t.Cleanup(server.Close)
	runBrowser(t, &fixture{env: []string{"PATH=" + os.Getenv("PATH")}}, "site-demo.cjs", args{"url": server.URL + "/index.html"})
}
