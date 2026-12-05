// Package templates renders nginx site configurations.
package templates

import (
	"embed"
	"errors"
	"strings"
	"text/template"
)

//go:embed *.conf.tmpl
var files embed.FS

var tmpl = template.Must(
	template.New("").
		Funcs(template.FuncMap{"join": strings.Join}).
		ParseFS(files, "*.conf.tmpl"),
)

// NginxConfig holds the values substituted into the site templates.
type NginxConfig struct {
	ServerNames       []string
	ProxyPass         string
	LocalDir          string
	SSLFullChainPath  string
	SSLPrivateKeyPath string
	// ChallengeRoot is the directory served by the plain HTTP config
	// while certbot obtains a certificate.
	ChallengeRoot string
}

// HTTPConfig renders the temporary plain-HTTP site used while certbot
// obtains a certificate.
func HTTPConfig(cfg NginxConfig) (string, error) {
	if len(cfg.ServerNames) == 0 {
		return "", errors.New("at least one server name is required")
	}
	if cfg.ChallengeRoot == "" {
		return "", errors.New("challenge root is required")
	}
	return render("http.conf.tmpl", cfg)
}

// HTTPSConfig renders the final site: an HTTP to HTTPS redirect plus a TLS
// server that proxies to ProxyPass or serves files from LocalDir.
func HTTPSConfig(cfg NginxConfig) (string, error) {
	if len(cfg.ServerNames) == 0 {
		return "", errors.New("at least one server name is required")
	}
	if cfg.SSLFullChainPath == "" || cfg.SSLPrivateKeyPath == "" {
		return "", errors.New("ssl certificate and key paths are required")
	}
	if (cfg.ProxyPass == "") == (cfg.LocalDir == "") {
		return "", errors.New("exactly one of proxy pass or local dir is required")
	}
	return render("https.conf.tmpl", cfg)
}

func render(name string, cfg NginxConfig) (string, error) {
	var sb strings.Builder
	if err := tmpl.ExecuteTemplate(&sb, name, cfg); err != nil {
		return "", err
	}
	return sb.String(), nil
}
