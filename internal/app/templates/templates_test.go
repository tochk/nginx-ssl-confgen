package templates

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata")

var (
	proxyConfig = NginxConfig{
		ServerNames:       []string{"example.com", "www.example.com"},
		ProxyPass:         "http://127.0.0.1:8080",
		SSLFullChainPath:  "/etc/letsencrypt/live/example.com/fullchain.pem",
		SSLPrivateKeyPath: "/etc/letsencrypt/live/example.com/privkey.pem",
	}
	localDirConfig = NginxConfig{
		ServerNames:       []string{"static.example.com"},
		LocalDir:          "/var/www/static",
		SSLFullChainPath:  "/etc/ssl/static/fullchain.pem",
		SSLPrivateKeyPath: "/etc/ssl/static/privkey.pem",
	}
	challengeConfig = NginxConfig{
		ServerNames:   []string{"example.com", "www.example.com"},
		ChallengeRoot: "/tmp/nginx-ssl-confgen/example.com",
	}
)

func TestGolden(t *testing.T) {
	t.Parallel()

	tests := []struct {
		golden string
		render func(NginxConfig) (string, error)
		cfg    NginxConfig
	}{
		{"https-proxy.conf", HTTPSConfig, proxyConfig},
		{"https-local-dir.conf", HTTPSConfig, localDirConfig},
		{"http-challenge.conf", HTTPConfig, challengeConfig},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()

			got, err := tt.render(tt.cfg)
			if err != nil {
				t.Fatalf("render: %v", err)
			}

			path := filepath.Join("testdata", tt.golden)
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test -update to create it)", err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s (run go test -update if intended)\n--- got ---\n%s--- want ---\n%s", path, got, want)
			}
		})
	}
}

func TestHTTPSConfigServesOnlyChosenBackend(t *testing.T) {
	t.Parallel()

	proxy, err := HTTPSConfig(proxyConfig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(proxy, "proxy_pass http://127.0.0.1:8080;") {
		t.Error("proxy config has no proxy_pass directive")
	}
	if strings.Contains(proxy, "root ") {
		t.Error("proxy config must not have a root directive")
	}

	local, err := HTTPSConfig(localDirConfig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(local, "root /var/www/static;") {
		t.Error("local dir config has no root directive")
	}
	if strings.Contains(local, "proxy_pass") {
		t.Error("local dir config must not have a proxy_pass directive")
	}
}

func TestRenderRejectsIncompleteConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		render func(NginxConfig) (string, error)
		cfg    NginxConfig
		errMsg string
	}{
		{
			name:   "http without server names",
			render: HTTPConfig,
			cfg:    NginxConfig{ChallengeRoot: "/tmp/x"},
			errMsg: "server name",
		},
		{
			name:   "http without challenge root",
			render: HTTPConfig,
			cfg:    NginxConfig{ServerNames: []string{"example.com"}},
			errMsg: "challenge root",
		},
		{
			name:   "https without server names",
			render: HTTPSConfig,
			cfg:    NginxConfig{ProxyPass: "http://127.0.0.1", SSLFullChainPath: "a", SSLPrivateKeyPath: "b"},
			errMsg: "server name",
		},
		{
			name:   "https without certificate",
			render: HTTPSConfig,
			cfg:    NginxConfig{ServerNames: []string{"example.com"}, ProxyPass: "http://127.0.0.1", SSLPrivateKeyPath: "b"},
			errMsg: "ssl certificate",
		},
		{
			name:   "https without key",
			render: HTTPSConfig,
			cfg:    NginxConfig{ServerNames: []string{"example.com"}, ProxyPass: "http://127.0.0.1", SSLFullChainPath: "a"},
			errMsg: "ssl certificate",
		},
		{
			name:   "https without backend",
			render: HTTPSConfig,
			cfg:    NginxConfig{ServerNames: []string{"example.com"}, SSLFullChainPath: "a", SSLPrivateKeyPath: "b"},
			errMsg: "exactly one",
		},
		{
			name:   "https with both backends",
			render: HTTPSConfig,
			cfg: NginxConfig{
				ServerNames: []string{"example.com"}, SSLFullChainPath: "a", SSLPrivateKeyPath: "b",
				ProxyPass: "http://127.0.0.1", LocalDir: "/var/www",
			},
			errMsg: "exactly one",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, err := tt.render(tt.cfg)
			if err == nil {
				t.Fatalf("expected error, got config:\n%s", out)
			}
			if !strings.Contains(err.Error(), tt.errMsg) {
				t.Errorf("error %q does not mention %q", err, tt.errMsg)
			}
		})
	}
}
