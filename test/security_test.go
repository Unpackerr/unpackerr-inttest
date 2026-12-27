//go:build integration

package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Unpackerr/unpackerr-inttest/internal/fixtures"
	"github.com/Unpackerr/unpackerr-inttest/internal/harness"
	"github.com/Unpackerr/unpackerr-inttest/internal/httpcap"
	"github.com/Unpackerr/unpackerr-inttest/internal/starrfake"
)

const (
	roleKeySonarr  = "unpackerr-inttest-sonarr-role-cccccccccccccccccccccccccccccccc"
	roleKeyGeneral = "unpackerr-inttest-general-role-dddddddddddddddddddddddddddddddd"
	roleKeyWeb     = "unpackerr-inttest-web-role-eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
)

func TestSecurityHeadersOnAPI(t *testing.T) {
	t.Parallel()

	h := harness.Start(t, harness.Options{})

	_, code, header, err := h.DoHeader("", http.MethodGet, "/api/system", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusOK {
		t.Fatalf("system %d", code)
	}

	if header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("nosniff %q", header.Get("X-Content-Type-Options"))
	}

	if header.Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("referrer %q", header.Get("Referrer-Policy"))
	}

	csp := header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("csp %q", csp)
	}
}

func TestCrossOriginWriteRejected(t *testing.T) {
	t.Parallel()

	h := harness.Start(t, harness.Options{})
	origin := http.Header{"Origin": []string{"http://evil.example"}}

	_, code, err := h.Do("", http.MethodPut, "/api/config/hooks", `{}`, origin)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusForbidden {
		t.Fatalf("cross-origin put %d", code)
	}

	_, code, err = h.Do("", http.MethodPut, "/api/config/hooks", `{}`, nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusOK {
		t.Fatalf("same-origin put %d", code)
	}
}

func TestCustomRoleCannotLeaveItsSection(t *testing.T) {
	t.Parallel()

	fake := newFake(t, starrfake.AppSonarr)
	h := startRoleUnpackerr(t, fake)

	_, code, err := h.Do(roleKeySonarr, http.MethodGet, "/api/config/sonarr", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusOK {
		t.Fatalf("sonarr get %d", code)
	}

	_, code, err = h.Do(roleKeySonarr, http.MethodGet, "/api/config/folders", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusForbidden {
		t.Fatalf("folders get %d", code)
	}

	_, code, err = h.Do(roleKeySonarr, http.MethodPut, "/api/config/folders",
		`{"buffer":20000,"folder":{}}`, nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusForbidden {
		t.Fatalf("folders put %d", code)
	}

	_, code, err = h.Do(roleKeyWeb, http.MethodPut, "/api/config/webserver", `{}`, nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusForbidden {
		t.Fatalf("webserver put %d", code)
	}
}

func TestCustomRoleCannotAddFilepathSecret(t *testing.T) {
	t.Parallel()

	secret := filepath.Join(t.TempDir(), "key.txt")
	if err := os.WriteFile(secret, []byte(harness.StarrAPIKey), 0o600); err != nil {
		t.Fatal(err)
	}

	fake := newFake(t, starrfake.AppSonarr)
	h := startRoleUnpackerr(t, fake)

	okBody, err := json.Marshal(map[string]any{
		"tv": map[string]string{
			"url":    fake.URL(),
			"apiKey": harness.StarrAPIKey,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	okResp, code, err := h.Do(roleKeySonarr, http.MethodPut, "/api/config/sonarr", string(okBody), nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusOK {
		t.Fatalf("plain sonarr put %d %s", code, okResp)
	}

	body, err := json.Marshal(map[string]any{
		"tv": map[string]string{
			"url":    fake.URL(),
			"apiKey": "filepath:" + secret,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, code, err := h.Do(roleKeySonarr, http.MethodPut, "/api/config/sonarr", string(body), nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusForbidden {
		t.Fatalf("filepath put %d %s", code, resp)
	}
}

func TestChangedStarrURLDoesNotSendStoredKey(t *testing.T) {
	t.Parallel()

	fake := newFake(t, starrfake.AppSonarr)
	h := startRoleUnpackerr(t, fake)

	var mu sync.Mutex
	var sawKey string

	dest := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		mu.Lock()
		sawKey = req.Header.Get("X-Api-Key")
		mu.Unlock()
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(dest.Close)

	payload, err := json.Marshal(map[string]string{"slug": "tv", "url": dest.URL})
	if err != nil {
		t.Fatal(err)
	}

	resp, code, err := h.Do(roleKeySonarr, http.MethodPost, "/api/config/sonarr/test", string(payload), nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusBadRequest {
		t.Fatalf("changed url test %d %s", code, resp)
	}

	mu.Lock()
	defer mu.Unlock()

	if sawKey != "" {
		t.Fatalf("stored starr key sent to new url: %q", sawKey)
	}
}

func TestConfigEnvFilteredBySection(t *testing.T) {
	t.Parallel()

	fake := newFake(t, starrfake.AppSonarr)
	h := harness.Start(t, harness.Options{
		Env: []string{
			"UN_DEBUG=true",
			"UN_PASSWORD_0=archive-secret",
			"UN_SONARR_TV_URL=" + fake.URL(),
			"UN_SONARR_TV_API_KEY=" + harness.StarrAPIKey,
		},
		Roles: map[string][]string{
			"generalreader": {"config:general:read"},
			"sonarrreader":  {"config:sonarr:read"},
		},
		APIKeys: []harness.APIKey{
			{Name: "generalreader", Key: roleKeyGeneral, Roles: []string{"generalreader"}},
			{Name: "sonarrreader", Key: roleKeySonarr, Roles: []string{"sonarrreader"}},
		},
		Starr: []harness.Starr{{
			Key: "tv", App: fake.App, URL: fake.URL(), APIKey: harness.StarrAPIKey,
		}},
	})

	general := getEnvMap(t, h, roleKeyGeneral)
	if general["DEBUG"] != "true" {
		t.Fatalf("general env %v", general)
	}

	if val, ok := general["PASSWORD_0"]; !ok || val != "" {
		t.Fatalf("general password env %v", general)
	}

	if _, ok := general["SONARR_TV_API_KEY"]; ok {
		t.Fatalf("general reader saw sonarr env %v", general)
	}

	sonarr := getEnvMap(t, h, roleKeySonarr)
	if sonarr["SONARR_TV_URL"] != fake.URL() || sonarr["SONARR_TV_API_KEY"] != "" {
		t.Fatalf("sonarr env %v", sonarr)
	}

	if _, ok := sonarr["DEBUG"]; ok {
		t.Fatalf("sonarr reader saw general env %v", sonarr)
	}

	admin := getEnvMap(t, h, h.APIKey)
	if admin["SONARR_TV_API_KEY"] != harness.StarrAPIKey || admin["PASSWORD_0"] != "archive-secret" {
		t.Fatalf("admin env %v", admin)
	}
}

func TestWebhookTemplateEncodesHostileTitle(t *testing.T) {
	t.Parallel()

	capture := httpcap.Start(t)
	fake := newFake(t, starrfake.AppSonarr)
	out, src := fixtures.DownloadSet(t, t.TempDir(), "SEC")
	fixtures.ZIP(t, filepath.Join(out, "show.zip"), src, "")

	title := "Show \"quoted\"\n</b>&inject"
	fake.Add(starrfake.Record{
		Title:      title,
		Status:     starrfake.StatusCompleted,
		OutputPath: out,
	})

	startStarr(t, fake, func(opts *harness.Options) {
		opts.Webhooks = []harness.Webhook{{
			Key:    "capture",
			URL:    capture.URL,
			Events: []int{0},
		}}
	})

	raw := capture.WaitRaw(t, harness.ExtractTimeout)

	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("webhook json: %v\n%s", err, raw)
	}

	event, _ := payload["unpackerr_eventtype"].(string)
	if event == "" || event == "forged" {
		t.Fatalf("event %q\n%s", event, raw)
	}

	ids, _ := payload["ids"].(map[string]any)
	got, _ := ids["title"].(string)
	if got != title {
		t.Fatalf("title %q want %q\n%s", got, title, raw)
	}
}

func startRoleUnpackerr(t *testing.T, fake *starrfake.Server) *harness.H {
	t.Helper()

	return harness.Start(t, harness.Options{
		Roles: map[string][]string{
			"sonarrwriter": {"config:sonarr:read", "config:sonarr:write"},
			"webwriter":    {"config:webserver:read", "config:webserver:write"},
		},
		APIKeys: []harness.APIKey{
			{Name: "sonarrwriter", Key: roleKeySonarr, Roles: []string{"sonarrwriter"}},
			{Name: "webwriter", Key: roleKeyWeb, Roles: []string{"webwriter"}},
		},
		Starr: []harness.Starr{{
			Key: "tv", App: fake.App, URL: fake.URL(), APIKey: harness.StarrAPIKey,
		}},
	})
}

func getEnvMap(t *testing.T, h *harness.H, key string) map[string]string {
	t.Helper()

	body, code, err := h.Do(key, http.MethodGet, "/api/config/env", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	if code != http.StatusOK {
		t.Fatalf("env %d %s", code, body)
	}

	var out map[string]string
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}

	return out
}
