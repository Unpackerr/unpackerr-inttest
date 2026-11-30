//go:build integration && ui

package ui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Unpackerr/unpackerr-inttest/internal/browser"
	"github.com/Unpackerr/unpackerr-inttest/internal/fixtures"
	"github.com/Unpackerr/unpackerr-inttest/internal/harness"
	"github.com/Unpackerr/unpackerr-inttest/internal/starrfake"
)

func TestDashboardShowsStarrDownload(t *testing.T) {
	t.Parallel()

	browser.RequireChrome(t)

	fake := starrfake.New(starrfake.AppSonarr, harness.StarrAPIKey)
	fake.Start()
	t.Cleanup(fake.Close)

	out, src := fixtures.DownloadSet(t, t.TempDir(), "UI")
	fixtures.ZIP(t, filepath.Join(out, "show.zip"), src, "")

	title := fixtures.SceneName("UI")
	fake.Add(starrfake.Record{
		Title:      title,
		Status:     starrfake.StatusCompleted,
		OutputPath: out,
		Protocol:   starrfake.ProtocolTorrent,
	})

	h := harness.Start(t, harness.Options{
		Upstreams: []string{"127.0.0.1/32"},
		Starr: []harness.Starr{{
			App:         fake.App,
			URL:         fake.URL(),
			APIKey:      harness.StarrAPIKey,
			DeleteDelay: time.Second,
		}},
	})

	ctx := browser.Open(t, h.BaseURL()+"/")
	browser.WaitText(ctx, t, "Overview", 15*time.Second)
	// The activity path button renders the queue id. For Starr that id is the
	// release title, and the download folder uses the same name.
	browser.WaitText(ctx, t, title, harness.ExtractTimeout)
}
