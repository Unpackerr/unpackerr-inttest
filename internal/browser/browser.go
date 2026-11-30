// Package browser drives the embedded Unpackerr UI with headless Chrome.
package browser

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const (
	unbuiltUI = "Unpackerr UI is not built"
	navLimit  = 30 * time.Second
	pollLimit = 5 * time.Second
	textLimit = 4000
)

// RequireChrome skips when Chrome or Chromium is not installed.
// In CI a missing browser fails the test.
func RequireChrome(t *testing.T) {
	t.Helper()

	if chromeBinary() == "" {
		absentf(t, "Chrome or Chromium not found")
	}
}

// Open checks that pageURL serves a built UI, then navigates to it.
// The returned context owns the browser until the test ends.
func Open(t *testing.T, pageURL string) context.Context {
	t.Helper()

	path := chromeBinary()
	if path == "" {
		absentf(t, "Chrome or Chromium not found")

		return nil
	}

	requireBuiltUI(t, pageURL)

	// The array's slice has no spare capacity, so append allocates a new backing array.
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(path),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("no-proxy-server", true),
		chromedp.WindowSize(1280, 900),
	)

	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancel := chromedp.NewContext(allocCtx)
	t.Cleanup(func() {
		cancel()
		allocCancel()
	})

	// The first call owns the browser process, so it must use ctx. A timeout
	// on that call would stop Chrome when the timeout ends.
	if err := chromedp.Do(ctx, chromedp.Func(func(context.Context, *chromedp.Target) error {
		return nil
	})); err != nil {
		t.Fatalf("start chrome: %v", err)
	}

	navCtx, navCancel := context.WithTimeout(ctx, navLimit)
	defer navCancel()

	if err := chromedp.Do(navCtx, chromedp.Navigate(pageURL)); err != nil {
		t.Fatalf("open %s: %v", pageURL, err)
	}

	return ctx
}

// WaitText polls the visible page text until substr appears.
func WaitText(ctx context.Context, t *testing.T, substr string, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)

	var (
		last    string
		lastErr error
	)

	for time.Now().Before(deadline) {
		text, err := innerText(ctx, time.Until(deadline))
		if err != nil {
			lastErr = err
		} else {
			last = text
			lastErr = nil

			if strings.Contains(text, substr) {
				return
			}
		}

		if !time.Now().Before(deadline) {
			break
		}

		time.Sleep(200 * time.Millisecond)
	}

	if len(last) > textLimit {
		last = last[:textLimit]
	}

	t.Fatalf("timeout waiting for %q: %v\n%s", substr, lastErr, last)
}

func innerText(parent context.Context, budget time.Duration) (string, error) {
	if budget > pollLimit {
		budget = pollLimit
	}

	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()

	text, err := chromedp.Run(ctx,
		chromedp.Evaluate[string](`document.body ? document.body.innerText : ""`),
	)
	if err != nil {
		return "", err
	}

	return text, nil
}

func requireBuiltUI(t *testing.T, pageURL string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", pageURL, err)
	}

	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}

	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", pageURL, res.StatusCode)
	}

	if strings.Contains(string(body), unbuiltUI) {
		absentf(t, "unpackerr UI is not built; npm run build in frontend, then rebuild the binary")
	}
}

func absentf(t *testing.T, format string, args ...any) {
	t.Helper()

	if os.Getenv("CI") != "" {
		t.Fatalf(format, args...)
	}

	t.Skipf(format, args...)
}

func chromeBinary() string {
	for _, key := range []string{"CHROME_BIN", "CHROME_PATH"} {
		if path := os.Getenv(key); path != "" {
			return path
		}
	}

	candidates := []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"chrome",
	}

	switch runtime.GOOS {
	case "darwin":
		candidates = append([]string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
		}, candidates...)
	case "windows":
		candidates = append(candidates,
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		)
	}

	for _, name := range candidates {
		path, err := exec.LookPath(name)
		if err == nil {
			return path
		}
	}

	return ""
}
