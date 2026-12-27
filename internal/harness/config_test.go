package harness

import (
	"strings"
	"testing"
	"time"
)

func TestRenderConfig(t *testing.T) {
	t.Parallel()

	h := &H{
		Addr:    "127.0.0.1:5656",
		APIKey:  DefaultAPIKey,
		LogFile: "/tmp/unpackerr.log",
	}
	body := renderConfig(h, defaultOptions(Options{
		Passwords: []string{Password},
		Starr: []Starr{{
			App:         "sonarr",
			URL:         "http://127.0.0.1:8989",
			APIKey:      StarrAPIKey,
			Protocols:   "torrent",
			DeleteDelay: time.Second,
		}},
		Folders: []Folder{{
			Key:            "watch",
			Path:           "/watch",
			Interval:       time.Second,
			ExcludePaths:   []string{"skip"},
			WaitExtensions: []string{".part"},
			SkipEmpty:      true,
			MaxNested:      2,
		}},
		Webhooks: []Webhook{{
			Key:    "capture",
			URL:    "http://127.0.0.1:9/hook",
			Events: []int{4, 5},
		}},
		HookIDs:    map[string]string{"url": "https://unpackerr.example"},
		HookTitles: map[string]string{"extracted": "Custom extracted"},
	}))

	for _, want := range []string{
		`ui_password = "noauth"`,
		`listen_addr = "127.0.0.1:5656"`,
		`[[webserver.api_keys]]`,
		`[sonarr.0]`,
		`api_key = "` + StarrAPIKey + `"`,
		`protocols = "torrent"`,
		`[folder.watch]`,
		`path = "/watch"`,
		`interval = "1s"`,
		`exclude_paths = ["skip"]`,
		`wait_extensions = [".part"]`,
		`skip_empty = true`,
		`max_nested = 2`,
		`passwords = ["` + Password + `"]`,
		`[hooks.custom_ids]`,
		`url = "https://unpackerr.example"`,
		`[hooks.titles]`,
		`extracted = "Custom extracted"`,
		`[webhook.capture]`,
		`events = [4, 5]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in:\n%s", want, body)
		}
	}

	if strings.Contains(body, "[folders]") {
		t.Fatalf("global [folders] interval must not be written:\n%s", body)
	}

	if strings.Contains(body, "[[folder]]") || strings.Contains(body, "[[sonarr]]") {
		t.Fatalf("legacy array tables still present:\n%s", body)
	}

	if strings.Contains(body, "upstreams") {
		t.Fatalf("upstreams rendered without Options.Upstreams:\n%s", body)
	}

	withUp := renderConfig(h, defaultOptions(Options{
		Upstreams: []string{"127.0.0.1/32"},
	}))
	if !strings.Contains(withUp, `upstreams = ["127.0.0.1/32"]`) {
		t.Fatalf("missing upstreams in:\n%s", withUp)
	}

	withRoles := renderConfig(h, defaultOptions(Options{
		Roles: map[string][]string{
			"sonarrwriter": {"config:sonarr:read", "config:sonarr:write"},
		},
		APIKeys: []APIKey{{
			Name:  "sonarrwriter",
			Key:   "unpackerr-inttest-role-key-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Roles: []string{"sonarrwriter"},
		}},
		Webhooks: []Webhook{{
			Key:          "discord",
			URL:          "https://discord.com/api/webhooks/1/token",
			Template:     "discord",
			TemplatePath: "/tmp/custom.tmpl",
			Nickname:     `bot "one"`,
		}},
	}))
	for _, want := range []string{
		`name = "sonarrwriter"`,
		`[webserver.roles.sonarrwriter]`,
		`permissions = ["config:sonarr:read", "config:sonarr:write"]`,
		`template = "discord"`,
		`template_path = "/tmp/custom.tmpl"`,
		`nickname = "bot \"one\""`,
	} {
		if !strings.Contains(withRoles, want) {
			t.Fatalf("missing %q in:\n%s", want, withRoles)
		}
	}
}
