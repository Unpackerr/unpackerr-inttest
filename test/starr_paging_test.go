//go:build integration

package test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Unpackerr/unpackerr-inttest/internal/fixtures"
	"github.com/Unpackerr/unpackerr-inttest/internal/harness"
	"github.com/Unpackerr/unpackerr-inttest/internal/starrfake"
)

// pagedQueueTotal is more than one 500-record page and not a multiple of it.
// The size matters: a full last page hides the bug.
const pagedQueueTotal = 555

// TestStarrQueuePastFirstPage puts the only finished download at the end of a
// queue that needs two pages. Unpackerr used to shrink pageSize for page 2, so
// Starr sent part of page 1 again and the last records were never seen.
// https://github.com/golift/starr/issues/223
func TestStarrQueuePastFirstPage(t *testing.T) {
	t.Parallel()

	type download struct{ app, title, out string }

	apps := starrfake.Apps()
	starrs := make([]harness.Starr, 0, len(apps))
	downloads := make([]download, 0, len(apps))

	for _, app := range apps {
		fake := newFake(t, app)
		for i := 1; i < pagedQueueTotal; i++ {
			fake.Add(starrfake.Record{
				Title:  fmt.Sprintf("Still.Downloading.%s.%03d", app, i),
				Status: starrfake.StatusDownloading,
			})
		}

		group := "PAGED" + strings.ToUpper(app)
		out, src := fixtures.DownloadSet(t, t.TempDir(), group)
		fixtures.ZIP(t, filepath.Join(out, "show.zip"), src, "")

		title := fixtures.SceneName(group)
		fake.Add(starrfake.Record{
			Title:      title,
			Status:     starrfake.StatusCompleted,
			OutputPath: out,
		})

		starrs = append(starrs, harness.Starr{App: app, URL: fake.URL()})
		downloads = append(downloads, download{app: app, title: title, out: out})
	}

	h := harness.Start(t, harness.Options{Starr: starrs})

	for _, item := range downloads {
		t.Run(item.app, func(t *testing.T) {
			t.Parallel()

			h.WaitQueue(t, item.title, "extracted", harness.ExtractTimeout)
			assertExtractedMarker(t, item.out)
		})
	}
}
