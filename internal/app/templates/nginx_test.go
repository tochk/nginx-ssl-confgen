package templates

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestNginxAcceptsConfigs runs `nginx -t` on every rendered config. It needs
// an nginx binary (set NGINX_BIN) and the right to bind ports 80 and 443,
// since nginx -t opens listening sockets: lower
// net.ipv4.ip_unprivileged_port_start, or run in a user and network
// namespace:
//
//	NGINX_BIN=$(command -v nginx) unshare -rn go test ./internal/app/templates/
func TestNginxAcceptsConfigs(t *testing.T) {
	nginx := os.Getenv("NGINX_BIN")
	if nginx == "" {
		t.Skip("set NGINX_BIN to check rendered configs with nginx -t")
	}

	// As root, nginx gives its temp dirs to "nobody", which fails in a user
	// namespace where that user is not mapped.
	var user string
	if os.Geteuid() == 0 {
		user = "user root root;"
	}

	certDir := t.TempDir()
	certPath, keyPath := writeSelfSignedCert(t, certDir)

	withCert := func(cfg NginxConfig) NginxConfig {
		cfg.SSLFullChainPath = certPath
		cfg.SSLPrivateKeyPath = keyPath
		return cfg
	}
	tests := []struct {
		name   string
		render func(NginxConfig) (string, error)
		cfg    NginxConfig
	}{
		{"https proxy", HTTPSConfig, withCert(proxyConfig)},
		{"https local dir", HTTPSConfig, withCert(localDirConfig)},
		{"http challenge", HTTPConfig, challengeConfig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			site, err := tt.render(tt.cfg)
			if err != nil {
				t.Fatal(err)
			}

			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "site.conf"), site)
			// Keep every path nginx touches inside dir so the check works
			// without root and never reads the host's nginx configuration.
			writeFile(t, filepath.Join(dir, "nginx.conf"), user+`
pid nginx.pid;
error_log stderr;
events {}
http {
    access_log off;
    client_body_temp_path tmp/body;
    proxy_temp_path tmp/proxy;
    fastcgi_temp_path tmp/fastcgi;
    uwsgi_temp_path tmp/uwsgi;
    scgi_temp_path tmp/scgi;
    include site.conf;
}
`)
			if err := os.Mkdir(filepath.Join(dir, "tmp"), 0o755); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(nginx, "-t", "-e", "stderr", "-p", dir+"/", "-c", "nginx.conf")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("nginx -t rejected the config: %v\n%s\n--- site.conf ---\n%s", err, out, site)
			}
		})
	}
}

func writeSelfSignedCert(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "example.com"},
		DNSNames:     []string{"example.com", "www.example.com", "static.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	certPath = filepath.Join(dir, "fullchain.pem")
	keyPath = filepath.Join(dir, "privkey.pem")
	writeFile(t, certPath, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	writeFile(t, keyPath, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})))
	return certPath, keyPath
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
