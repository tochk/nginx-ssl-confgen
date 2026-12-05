package main

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"nginx-ssl-confgen/internal/app/templates"
)

const (
	nginxTest    = "nginx -t"
	nginxRestart = "systemctl restart nginx"
)

// fakeRunner records commands instead of running them. If hook is set, it is
// called for every command and its result is returned.
type fakeRunner struct {
	calls []string
	hook  func(cmd string) error
}

func (f *fakeRunner) run(name string, args ...string) error {
	cmd := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, cmd)
	if f.hook != nil {
		return f.hook(cmd)
	}
	return nil
}

// sandbox is a pair of nginx config directories and a challenge directory
// base, all inside a temporary directory.
type sandbox struct {
	available, enabled, challengeBase string
}

func newSandbox(t *testing.T) sandbox {
	t.Helper()
	root := t.TempDir()
	s := sandbox{
		available:     filepath.Join(root, "sites-available"),
		enabled:       filepath.Join(root, "sites-enabled"),
		challengeBase: filepath.Join(root, "challenge"),
	}
	for _, dir := range []string{s.available, s.enabled} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s sandbox) generator(t *testing.T, r *fakeRunner, args ...string) *generator {
	t.Helper()
	args = append([]string{"-nginx-conf-dir=" + s.available, "-nginx-conf-dir-enabled=" + s.enabled}, args...)
	opts, err := parseFlags(args, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	return &generator{
		opts:          opts,
		log:           slog.New(slog.DiscardHandler),
		runCmd:        r.run,
		challengeBase: s.challengeBase,
	}
}

// assertEnabled checks that the enabled symlink for domain points at the
// config in the available directory and that the config holds want.
func (s sandbox) assertEnabled(t *testing.T, domain, want string) {
	t.Helper()
	link := filepath.Join(s.enabled, domain+".conf")
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("site is not enabled: %v", err)
	}
	if wantTarget := filepath.Join(s.available, domain+".conf"); target != wantTarget {
		t.Errorf("symlink points to %q, want %q", target, wantTarget)
	}
	got, err := os.ReadFile(link)
	if err != nil {
		t.Fatalf("reading config through symlink: %v", err)
	}
	if string(got) != want {
		t.Errorf("enabled config differs\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

func mustRender(t *testing.T, render func(templates.NginxConfig) (string, error), cfg templates.NginxConfig) string {
	t.Helper()
	out, err := render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertCalls(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("commands run:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

var existingCertArgs = []string{
	"-servers=example.com,www.example.com",
	"-proxy-pass=http://127.0.0.1:8080",
	"-ssl-full-chain=/etc/ssl/example/fullchain.pem",
	"-ssl-private-key=/etc/ssl/example/privkey.pem",
}

var existingCertConfig = templates.NginxConfig{
	ServerNames:       []string{"example.com", "www.example.com"},
	ProxyPass:         "http://127.0.0.1:8080",
	SSLFullChainPath:  "/etc/ssl/example/fullchain.pem",
	SSLPrivateKeyPath: "/etc/ssl/example/privkey.pem",
}

func TestGenerateWithExistingCertificate(t *testing.T) {
	t.Parallel()

	s := newSandbox(t)
	r := &fakeRunner{}
	if err := s.generator(t, r, existingCertArgs...).generate(); err != nil {
		t.Fatal(err)
	}

	s.assertEnabled(t, "example.com", mustRender(t, templates.HTTPSConfig, existingCertConfig))
	assertCalls(t, r.calls, nginxTest, nginxRestart)
	if _, err := os.Stat(s.challengeBase); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("challenge directory must not be created without -generate-ssl, stat err = %v", err)
	}
}

func TestGenerateServesLocalDir(t *testing.T) {
	t.Parallel()

	s := newSandbox(t)
	r := &fakeRunner{}
	g := s.generator(t, r,
		"-servers=static.example.com",
		"-local-dir=/var/www/static",
		"-ssl-full-chain=/c.pem",
		"-ssl-private-key=/k.pem",
	)
	if err := g.generate(); err != nil {
		t.Fatal(err)
	}

	s.assertEnabled(t, "static.example.com", mustRender(t, templates.HTTPSConfig, templates.NginxConfig{
		ServerNames:       []string{"static.example.com"},
		LocalDir:          "/var/www/static",
		SSLFullChainPath:  "/c.pem",
		SSLPrivateKeyPath: "/k.pem",
	}))
}

func TestGenerateReplacesExistingSite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prepare func(t *testing.T, s sandbox, link string)
	}{
		{
			name: "symlink to previous config",
			prepare: func(t *testing.T, s sandbox, link string) {
				t.Helper()
				conf := filepath.Join(s.available, "example.com.conf")
				if err := os.WriteFile(conf, []byte("old config"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(conf, link); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "dangling symlink",
			prepare: func(t *testing.T, s sandbox, link string) {
				t.Helper()
				if err := os.Symlink(filepath.Join(s.available, "deleted.conf"), link); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "regular file",
			prepare: func(t *testing.T, _ sandbox, link string) {
				t.Helper()
				if err := os.WriteFile(link, []byte("copied config"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newSandbox(t)
			tt.prepare(t, s, filepath.Join(s.enabled, "example.com.conf"))

			if err := s.generator(t, &fakeRunner{}, existingCertArgs...).generate(); err != nil {
				t.Fatal(err)
			}
			s.assertEnabled(t, "example.com", mustRender(t, templates.HTTPSConfig, existingCertConfig))
		})
	}
}

func TestGenerateWithRelativeDirs(t *testing.T) {
	s := newSandbox(t)
	t.Chdir(filepath.Dir(s.available))

	g := s.generator(t, &fakeRunner{}, existingCertArgs...)
	g.opts.confDir = "sites-available"
	g.opts.enabledDir = "sites-enabled/"
	if err := g.generate(); err != nil {
		t.Fatal(err)
	}

	// The symlink must not be relative: nginx would resolve it against
	// sites-enabled, not the directory the tool was run from.
	s.assertEnabled(t, "example.com", mustRender(t, templates.HTTPSConfig, existingCertConfig))
}

func TestGenerateWithLetsEncrypt(t *testing.T) {
	t.Parallel()

	s := newSandbox(t)
	challengeRoot := filepath.Join(s.challengeBase, "example.com")
	certbot := "certbot --non-interactive --agree-tos --nginx --email admin@example.com -d example.com -d www.example.com"

	r := &fakeRunner{}
	r.hook = func(cmd string) error {
		if cmd != certbot {
			return nil
		}
		// certbot --nginx needs nginx to already serve the domains over
		// plain HTTP.
		assertCalls(t, r.calls, nginxTest, nginxRestart, certbot)
		if info, err := os.Stat(challengeRoot); err != nil || !info.IsDir() {
			t.Errorf("challenge root %s is not a directory: %v", challengeRoot, err)
		}
		s.assertEnabled(t, "example.com", mustRender(t, templates.HTTPConfig, templates.NginxConfig{
			ServerNames:   []string{"example.com", "www.example.com"},
			ChallengeRoot: challengeRoot,
		}))
		return nil
	}

	g := s.generator(t, r,
		"-servers=example.com,www.example.com",
		"-proxy-pass=http://127.0.0.1:8080",
		"-generate-ssl",
		"-email=admin@example.com",
		"-agree-tos",
	)
	if err := g.generate(); err != nil {
		t.Fatal(err)
	}

	assertCalls(t, r.calls, nginxTest, nginxRestart, certbot, nginxTest, nginxRestart)
	s.assertEnabled(t, "example.com", mustRender(t, templates.HTTPSConfig, templates.NginxConfig{
		ServerNames:       []string{"example.com", "www.example.com"},
		ProxyPass:         "http://127.0.0.1:8080",
		SSLFullChainPath:  "/etc/letsencrypt/live/example.com/fullchain.pem",
		SSLPrivateKeyPath: "/etc/letsencrypt/live/example.com/privkey.pem",
	}))
}

func TestGenerateFailures(t *testing.T) {
	t.Parallel()

	letsEncryptArgs := []string{
		"-servers=example.com",
		"-proxy-pass=http://127.0.0.1:8080",
		"-generate-ssl",
		"-email=admin@example.com",
		"-agree-tos",
	}
	certbot := "certbot --non-interactive --agree-tos --nginx --email admin@example.com -d example.com"
	errBoom := errors.New("boom")
	failOn := func(failing string) func(string) error {
		return func(cmd string) error {
			if cmd == failing {
				return errBoom
			}
			return nil
		}
	}

	tests := []struct {
		name      string
		args      []string
		hook      func(string) error
		breakFS   func(t *testing.T, s sandbox)
		errMsg    string
		wantCalls []string
		// leavesHTTPSite: the temporary HTTP site is still enabled.
		leavesHTTPSite bool
	}{
		{
			name:      "nginx config test fails",
			args:      existingCertArgs,
			hook:      failOn(nginxTest),
			errMsg:    "can't restart nginx",
			wantCalls: []string{nginxTest},
		},
		{
			name:      "nginx restart fails",
			args:      existingCertArgs,
			hook:      failOn(nginxRestart),
			errMsg:    "can't restart nginx",
			wantCalls: []string{nginxTest, nginxRestart},
		},
		{
			name:           "certbot fails",
			args:           letsEncryptArgs,
			hook:           failOn(certbot),
			errMsg:         "can't generate cert with certbot",
			wantCalls:      []string{nginxTest, nginxRestart, certbot},
			leavesHTTPSite: true,
		},
		{
			name: "available dir missing",
			args: existingCertArgs,
			breakFS: func(t *testing.T, s sandbox) {
				t.Helper()
				if err := os.Remove(s.available); err != nil {
					t.Fatal(err)
				}
			},
			errMsg: "can't enable https config",
		},
		{
			name: "enabled dir missing",
			args: existingCertArgs,
			breakFS: func(t *testing.T, s sandbox) {
				t.Helper()
				if err := os.Remove(s.enabled); err != nil {
					t.Fatal(err)
				}
			},
			errMsg: "can't enable https config",
		},
		{
			name: "challenge dir cannot be created",
			args: letsEncryptArgs,
			breakFS: func(t *testing.T, s sandbox) {
				t.Helper()
				if err := os.WriteFile(s.challengeBase, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			errMsg: "can't create challenge directory",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newSandbox(t)
			if tt.breakFS != nil {
				tt.breakFS(t, s)
			}
			r := &fakeRunner{hook: tt.hook}

			err := s.generator(t, r, tt.args...).generate()
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.errMsg) {
				t.Errorf("error %q does not contain %q", err, tt.errMsg)
			}
			if tt.hook != nil && !errors.Is(err, errBoom) {
				t.Errorf("error %q does not wrap the command error", err)
			}
			assertCalls(t, r.calls, tt.wantCalls...)
			if tt.leavesHTTPSite {
				s.assertEnabled(t, "example.com", mustRender(t, templates.HTTPConfig, templates.NginxConfig{
					ServerNames:   []string{"example.com"},
					ChallengeRoot: filepath.Join(s.challengeBase, "example.com"),
				}))
			}
		})
	}
}

func TestExecCommand(t *testing.T) {
	t.Parallel()

	if err := execCommand("true"); err != nil {
		t.Errorf("true: unexpected error %v", err)
	}

	err := execCommand("sh", "-c", "echo out; echo boom >&2; exit 3")
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("expected exit code 3, got %v", err)
	}
	for _, want := range []string{"sh -c", "exit status 3", "out", "boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}

	if err := execCommand("false"); err == nil || err.Error() != "false: exit status 1" {
		t.Errorf("false: got %v, want %q", err, "false: exit status 1")
	}

	if err := execCommand("nginx-ssl-confgen-no-such-binary"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("missing binary: got %v, want exec.ErrNotFound", err)
	}
}
