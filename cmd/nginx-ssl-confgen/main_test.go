package main

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		hook     func(cmd string) error
		wantCode int
		wantLog  []string
	}{
		{
			name:     "success",
			args:     existingCertArgs,
			wantCode: 0,
			wantLog:  []string{"nginx restarted successfully", "completed!"},
		},
		{
			name:     "help",
			args:     []string{"-h"},
			wantCode: 0,
			wantLog:  []string{"Usage of nginx-ssl-confgen"},
		},
		{
			name:     "invalid flags",
			args:     []string{"-servers=example.com", "-proxy-pass=localhost:8080", "-ssl-full-chain=/c.pem", "-ssl-private-key=/k.pem"},
			wantCode: 2,
			wantLog:  []string{"level=ERROR", "proxy_pass must contain http:// or https:// prefix"},
		},
		{
			name: "command fails",
			args: existingCertArgs,
			hook: func(cmd string) error {
				if cmd == nginxTest {
					return errors.New("nginx: [emerg] unexpected end of file")
				}
				return nil
			},
			wantCode: 1,
			wantLog:  []string{"level=ERROR", "unexpected end of file"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newSandbox(t)
			args := append([]string{"-nginx-conf-dir=" + s.available, "-nginx-conf-dir-enabled=" + s.enabled}, tt.args...)
			r := &fakeRunner{hook: tt.hook}
			var stderr strings.Builder

			if code := run(args, &stderr, r.run); code != tt.wantCode {
				t.Errorf("exit code %d, want %d", code, tt.wantCode)
			}
			for _, want := range tt.wantLog {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("output does not contain %q:\n%s", want, stderr.String())
				}
			}
			if tt.wantCode == 2 {
				if len(r.calls) > 0 {
					t.Errorf("commands ran despite invalid flags: %v", r.calls)
				}
				for _, dir := range []string{s.available, s.enabled} {
					if entries, _ := os.ReadDir(dir); len(entries) > 0 {
						t.Errorf("%s was written to despite invalid flags", dir)
					}
				}
			}
		})
	}
}
