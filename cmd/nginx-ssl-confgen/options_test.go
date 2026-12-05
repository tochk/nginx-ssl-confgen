package main

import (
	"errors"
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParseFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want options
	}{
		{
			name: "proxy with existing certificate and default dirs",
			args: []string{
				"-servers=example.com,www.example.com",
				"-proxy-pass=http://127.0.0.1:8080",
				"-ssl-full-chain=/etc/ssl/fullchain.pem",
				"-ssl-private-key=/etc/ssl/privkey.pem",
			},
			want: options{
				confDir:       "/etc/nginx/sites-available/",
				enabledDir:    "/etc/nginx/sites-enabled/",
				servers:       []string{"example.com", "www.example.com"},
				proxyPass:     "http://127.0.0.1:8080",
				sslFullChain:  "/etc/ssl/fullchain.pem",
				sslPrivateKey: "/etc/ssl/privkey.pem",
			},
		},
		{
			name: "local dir with custom nginx dirs",
			args: []string{
				"-nginx-conf-dir=/srv/available",
				"-nginx-conf-dir-enabled=/srv/enabled",
				"-servers=static.example.com",
				"-local-dir=/var/www/static",
				"-ssl-full-chain=/c.pem",
				"-ssl-private-key=/k.pem",
			},
			want: options{
				confDir:       "/srv/available",
				enabledDir:    "/srv/enabled",
				servers:       []string{"static.example.com"},
				localDir:      "/var/www/static",
				sslFullChain:  "/c.pem",
				sslPrivateKey: "/k.pem",
			},
		},
		{
			name: "server list is trimmed and empty entries dropped",
			args: []string{
				"-servers= example.com ,\twww.example.com,, ,",
				"-proxy-pass=https://backend",
				"-ssl-full-chain=/c.pem",
				"-ssl-private-key=/k.pem",
			},
			want: options{
				confDir:       "/etc/nginx/sites-available/",
				enabledDir:    "/etc/nginx/sites-enabled/",
				servers:       []string{"example.com", "www.example.com"},
				proxyPass:     "https://backend",
				sslFullChain:  "/c.pem",
				sslPrivateKey: "/k.pem",
			},
		},
		{
			name: "letsencrypt paths come from the first server and override given ones",
			args: []string{
				"-servers=example.com,www.example.com",
				"-proxy-pass=http://127.0.0.1:8080",
				"-generate-ssl",
				"-email=admin@example.com",
				"-agree-tos",
				"-ssl-full-chain=/ignored.pem",
			},
			want: options{
				confDir:       "/etc/nginx/sites-available/",
				enabledDir:    "/etc/nginx/sites-enabled/",
				servers:       []string{"example.com", "www.example.com"},
				proxyPass:     "http://127.0.0.1:8080",
				generateSSL:   true,
				email:         "admin@example.com",
				agreeTOS:      true,
				sslFullChain:  "/etc/letsencrypt/live/example.com/fullchain.pem",
				sslPrivateKey: "/etc/letsencrypt/live/example.com/privkey.pem",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseFlags(tt.args, io.Discard)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", *got, tt.want)
			}
		})
	}
}

func TestParseFlagsErrors(t *testing.T) {
	t.Parallel()

	ssl := []string{"-ssl-full-chain=/c.pem", "-ssl-private-key=/k.pem"}
	tests := []struct {
		name   string
		args   []string
		errMsg string
	}{
		{
			name:   "no servers",
			args:   append([]string{"-proxy-pass=http://localhost"}, ssl...),
			errMsg: "servers flag must not be empty",
		},
		{
			name:   "only separators in servers",
			args:   append([]string{"-servers= , ,", "-proxy-pass=http://localhost"}, ssl...),
			errMsg: "servers flag must not be empty",
		},
		{
			name:   "neither proxy pass nor local dir",
			args:   append([]string{"-servers=example.com"}, ssl...),
			errMsg: "proxy pass or local dir not provided",
		},
		{
			name:   "both proxy pass and local dir",
			args:   append([]string{"-servers=example.com", "-proxy-pass=http://localhost", "-local-dir=/var/www"}, ssl...),
			errMsg: "select one of the proxy pass or local dir",
		},
		{
			name:   "proxy pass without scheme",
			args:   append([]string{"-servers=example.com", "-proxy-pass=localhost:8080"}, ssl...),
			errMsg: "proxy_pass must contain http:// or https://",
		},
		{
			name:   "missing private key",
			args:   []string{"-servers=example.com", "-proxy-pass=http://localhost", "-ssl-full-chain=/c.pem"},
			errMsg: "ssl full chain and private key must be not empty",
		},
		{
			name:   "missing full chain",
			args:   []string{"-servers=example.com", "-proxy-pass=http://localhost", "-ssl-private-key=/k.pem"},
			errMsg: "ssl full chain and private key must be not empty",
		},
		{
			name:   "letsencrypt without email",
			args:   []string{"-servers=example.com", "-proxy-pass=http://localhost", "-generate-ssl", "-agree-tos"},
			errMsg: "email",
		},
		{
			name:   "letsencrypt without accepting tos",
			args:   []string{"-servers=example.com", "-proxy-pass=http://localhost", "-generate-ssl", "-email=a@example.com"},
			errMsg: "agree letsencrypt tos",
		},
		{
			// Without the check, "true" would end flag parsing and -email
			// and -agree-tos would be ignored.
			name: "positional argument",
			args: []string{
				"-servers=example.com", "-proxy-pass=http://localhost",
				"-generate-ssl", "true", "-email=a@example.com", "-agree-tos",
			},
			errMsg: `unexpected argument "true"`,
		},
		{
			name:   "unknown flag",
			args:   []string{"-server=example.com"},
			errMsg: "flag provided but not defined: -server",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseFlags(tt.args, io.Discard)
			if err == nil {
				t.Fatalf("expected error, got %+v", *got)
			}
			if !strings.Contains(err.Error(), tt.errMsg) {
				t.Errorf("error %q does not contain %q", err, tt.errMsg)
			}
		})
	}
}

func TestParseFlagsHelp(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	_, err := parseFlags([]string{"-h"}, &out)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
	for _, want := range []string{"Usage of nginx-ssl-confgen", "-servers", "-generate-ssl", "-proxy-pass"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("usage output does not contain %q:\n%s", want, out.String())
		}
	}
}

func TestCheckPrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		proxyPass string
		wantErr   bool
	}{
		{proxyPass: "http://localhost:8080"},
		{proxyPass: "https://example.com"},
		{proxyPass: "http://unix:/run/app.sock"},
		{proxyPass: ""},
		{proxyPass: "ftp://localhost:8080", wantErr: true},
		{proxyPass: "localhost:8080", wantErr: true},
		{proxyPass: "localhost:8080/http://", wantErr: true},
		{proxyPass: " http://localhost", wantErr: true},
	}
	for _, tt := range tests {
		err := checkPrefix(tt.proxyPass)
		if (err != nil) != tt.wantErr {
			t.Errorf("checkPrefix(%q) error = %v, wantErr %v", tt.proxyPass, err, tt.wantErr)
		}
	}
}
