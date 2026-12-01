// Package config loads the game server configuration from a YAML file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	// DefaultFile is the configuration file read from the working directory.
	DefaultFile = ".config.yaml"

	// SampleFile is the documented template to copy DefaultFile from.
	SampleFile = "config.sample.yaml"

	// DefaultRWTimeout timeout for both reads and writes to a socket.
	DefaultRWTimeout = 10 * time.Second

	// DefaultHost is the address the server listens on.
	DefaultHost = "127.0.0.1"

	// DefaultPort is the port the server binds to.
	DefaultPort = "8090"
)

var (
	errNoHost        = errors.New("server.host is empty")
	errBadPort       = errors.New("server.port must be a number from 1 to 65535")
	errBadRWTimeout  = errors.New("server.rw_timeout must be positive")
	errBadContentURL = errors.New("content_server.url must be an http(s) URL")
	errNoAuthToken   = errors.New("content_server.auth_token is required when content_server.url is set")
)

// Config is the game server configuration. See config.sample.yaml for
// what every field means.
type Config struct {
	Server struct {
		// Host is the address the server listens on.
		Host string `yaml:"host"`
		// Port the server binds to.
		Port string `yaml:"port"`
		// RWTimeout is the read and write timeout for socket operations.
		RWTimeout time.Duration `yaml:"rw_timeout"`
	} `yaml:"server"`

	ContentServer struct {
		// URL is the base URL of the content server, e.g.
		// "http://localhost:8080". Empty disables match reporting.
		URL string `yaml:"url"`
		// AuthToken authenticates the game server on the content server;
		// it matches the content server's game_server_auth_token.
		AuthToken string `yaml:"auth_token"` //nolint:gosec // a config field, not a hardcoded secret
	} `yaml:"content_server"`

	GameTicket struct {
		// PublicKey is the base64-encoded Ed25519 public key matching the
		// content server's game_ticket.private_key. Empty means game
		// tickets are not accepted and everyone plays as a guest.
		PublicKey string `yaml:"public_key"`
	} `yaml:"game_ticket"`
}

// Default returns the configuration used for keys the file leaves out.
func Default() *Config {
	cfg := &Config{}
	cfg.Server.Host = DefaultHost
	cfg.Server.Port = DefaultPort
	cfg.Server.RWTimeout = DefaultRWTimeout

	return cfg
}

var (
	loadOnce     sync.Once
	serverConfig *Config
	errLoad      error
)

// Load reads [DefaultFile] once and keeps it for [Get].
func Load() (*Config, error) {
	loadOnce.Do(func() {
		serverConfig, errLoad = FromFile(DefaultFile)
	})

	return serverConfig, errLoad
}

// Get returns the configuration read by [Load]; nil before it.
func Get() *Config {
	return serverConfig
}

// FromFile reads the configuration from a YAML file on top of [Default]
// and validates it. Unknown keys are an error, so a typo does not go
// unnoticed.
func FromFile(filename string) (*Config, error) {
	data, err := os.ReadFile(filename) //nolint:gosec // the path comes from the operator, not from a request
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s not found: copy %s to %s and adjust it: %w", filename, SampleFile, filename, err)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", filename, err)
	}

	cfg := Default()

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	err = dec.Decode(cfg)
	if err != nil && !errors.Is(err, io.EOF) { // io.EOF: the file is empty
		return nil, fmt.Errorf("parse %s: %w", filename, err)
	}

	err = cfg.validate()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.Server.Host == "" {
		return errNoHost
	}

	port, err := strconv.ParseUint(c.Server.Port, 10, 16)
	if err != nil || port == 0 {
		return errBadPort
	}

	if c.Server.RWTimeout <= 0 {
		return errBadRWTimeout
	}

	if c.ContentServer.URL != "" {
		u, err := url.Parse(c.ContentServer.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errBadContentURL
		}

		if c.ContentServer.AuthToken == "" {
			return errNoAuthToken
		}
	}

	return nil
}
