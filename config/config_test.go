package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/goplease-game/game-server/config"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), config.DefaultFile)
	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestFromFile(t *testing.T) {
	cfg, err := config.FromFile(writeConfig(t, `
server:
  host: 0.0.0.0
  port: 9000
  rw_timeout: 500ms
content_server:
  url: http://localhost:8080
  auth_token: token
game_ticket:
  public_key: key
`))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Server.Host != "0.0.0.0" || cfg.Server.Port != "9000" || cfg.Server.RWTimeout != 500*time.Millisecond {
		t.Errorf("server = %+v", cfg.Server)
	}
	if cfg.ContentServer.URL != "http://localhost:8080" || cfg.ContentServer.AuthToken != "token" {
		t.Errorf("content_server = %+v", cfg.ContentServer)
	}
	if cfg.GameTicket.PublicKey != "key" {
		t.Errorf("game_ticket.public_key = %q", cfg.GameTicket.PublicKey)
	}
}

func TestFromFileDefaults(t *testing.T) {
	for name, content := range map[string]string{
		"empty file":   "",
		"partial file": "server:\n  port: 8090\n",
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.FromFile(writeConfig(t, content))
			if err != nil {
				t.Fatal(err)
			}

			def := config.Default()
			if cfg.Server != def.Server {
				t.Errorf("server = %+v, want defaults %+v", cfg.Server, def.Server)
			}
			if cfg.ContentServer.URL != "" || cfg.GameTicket.PublicKey != "" {
				t.Errorf("reporting and tickets must be off by default: %+v", cfg)
			}
		})
	}
}

func TestSampleIsValid(t *testing.T) {
	_, err := config.FromFile(filepath.Join("..", config.SampleFile))
	if err != nil {
		t.Fatal(err)
	}
}

func TestFromFileErrors(t *testing.T) {
	tests := map[string]string{
		"unknown key":          "server:\n  prot: 8090\n",
		"bad port":             "server:\n  port: http\n",
		"port out of range":    "server:\n  port: 70000\n",
		"bad timeout":          "server:\n  rw_timeout: soon\n",
		"zero timeout":         "server:\n  rw_timeout: 0s\n",
		"empty host":           "server:\n  host: \"\"\n",
		"url without scheme":   "content_server:\n  url: localhost:8080\n  auth_token: token\n",
		"url without token":    "content_server:\n  url: http://localhost:8080\n",
		"not a mapping at all": "- server\n",
	}

	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := config.FromFile(writeConfig(t, content))
			if err == nil {
				t.Error("want an error")
			}
		})
	}

	t.Run("missing file", func(t *testing.T) {
		_, err := config.FromFile(filepath.Join(t.TempDir(), config.DefaultFile))
		if err == nil {
			t.Error("want an error")
		}
	})
}
