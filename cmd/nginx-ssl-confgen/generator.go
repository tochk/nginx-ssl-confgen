package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"nginx-ssl-confgen/internal/app/templates"
)

const defaultChallengeBase = "/tmp/nginx-ssl-confgen"

// runFunc runs an external command. The returned error should carry the
// command's output so failures can be diagnosed.
type runFunc func(name string, args ...string) error

type generator struct {
	opts   *options
	log    *slog.Logger
	runCmd runFunc
	// challengeBase is where the per-domain directory served by the
	// temporary HTTP config is created.
	challengeBase string
}

func (g *generator) generate() error {
	cfg := templates.NginxConfig{
		ServerNames:       g.opts.servers,
		ProxyPass:         g.opts.proxyPass,
		LocalDir:          g.opts.localDir,
		SSLFullChainPath:  g.opts.sslFullChain,
		SSLPrivateKeyPath: g.opts.sslPrivateKey,
	}

	if g.opts.generateSSL {
		if err := g.obtainCertificate(cfg); err != nil {
			return err
		}
	}

	conf, err := templates.HTTPSConfig(cfg)
	if err != nil {
		return fmt.Errorf("can't render https config: %w", err)
	}
	if err := g.enableSite(conf); err != nil {
		return fmt.Errorf("can't enable https config: %w", err)
	}
	if err := g.restartNginx(); err != nil {
		return fmt.Errorf("can't restart nginx: %w", err)
	}
	return nil
}

// obtainCertificate enables a plain HTTP site for the domains and runs
// certbot against it.
func (g *generator) obtainCertificate(cfg templates.NginxConfig) error {
	g.log.Info("generating SSL cert")

	cfg.ChallengeRoot = filepath.Join(g.challengeBase, g.opts.servers[0])
	if err := os.MkdirAll(cfg.ChallengeRoot, 0o755); err != nil {
		return fmt.Errorf("can't create challenge directory: %w", err)
	}
	conf, err := templates.HTTPConfig(cfg)
	if err != nil {
		return fmt.Errorf("can't render http config: %w", err)
	}
	if err := g.enableSite(conf); err != nil {
		return fmt.Errorf("can't enable http config: %w", err)
	}
	if err := g.restartNginx(); err != nil {
		return fmt.Errorf("can't restart nginx: %w", err)
	}

	g.log.Info("running certbot")
	if err := g.runCmd("certbot", certbotArgs(g.opts.email, g.opts.servers)...); err != nil {
		return fmt.Errorf("can't generate cert with certbot: %w", err)
	}
	g.log.Info("certificates generated successfully")
	return nil
}

func certbotArgs(email string, servers []string) []string {
	args := make([]string, 0, 5+2*len(servers))
	args = append(args, "--non-interactive", "--agree-tos", "--nginx", "--email", email)
	for _, srv := range servers {
		args = append(args, "-d", srv)
	}
	return args
}

// enableSite writes the site config named after the first server into the
// available directory and points the enabled-directory symlink at it,
// replacing whatever was there before.
func (g *generator) enableSite(conf string) error {
	name := g.opts.servers[0] + ".conf"

	// The symlink target must be absolute: a relative one would be resolved
	// against the enabled directory.
	confPath, err := filepath.Abs(filepath.Join(g.opts.confDir, name))
	if err != nil {
		return err
	}
	if err := os.WriteFile(confPath, []byte(conf), 0o644); err != nil {
		return err
	}

	link := filepath.Join(g.opts.enabledDir, name)
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("can't remove old symlink: %w", err)
	}
	return os.Symlink(confPath, link)
}

func (g *generator) restartNginx() error {
	g.log.Info("checking nginx configuration")
	if err := g.runCmd("nginx", "-t"); err != nil {
		return err
	}

	g.log.Info("nginx config OK, restarting nginx")
	if err := g.runCmd("systemctl", "restart", "nginx"); err != nil {
		return err
	}

	g.log.Info("nginx restarted successfully")
	return nil
}

// execCommand runs a command and, on failure, returns an error that
// includes its combined output.
func execCommand(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		cmd := strings.Join(append([]string{name}, args...), " ")
		if out = bytes.TrimSpace(out); len(out) > 0 {
			return fmt.Errorf("%s: %w: %s", cmd, err, out)
		}
		return fmt.Errorf("%s: %w", cmd, err)
	}
	return nil
}
