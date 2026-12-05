package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const letsEncryptLiveDir = "/etc/letsencrypt/live"

type options struct {
	confDir       string
	enabledDir    string
	servers       []string
	proxyPass     string
	localDir      string
	sslFullChain  string
	sslPrivateKey string
	generateSSL   bool
	email         string
	agreeTOS      bool
}

// parseFlags parses and validates command line arguments. Usage and parse
// errors are printed to output.
func parseFlags(args []string, output io.Writer) (*options, error) {
	var (
		o       options
		servers string
	)

	fs := flag.NewFlagSet("nginx-ssl-confgen", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&o.confDir, "nginx-conf-dir", "/etc/nginx/sites-available/", "nginx sites available directory")
	fs.StringVar(&o.enabledDir, "nginx-conf-dir-enabled", "/etc/nginx/sites-enabled/", "nginx sites enabled directory")
	fs.StringVar(&servers, "servers", "", "comma-separated domains list")
	fs.StringVar(&o.proxyPass, "proxy-pass", "", "proxy pass server")
	fs.StringVar(&o.localDir, "local-dir", "", "http files directory")
	fs.StringVar(&o.sslFullChain, "ssl-full-chain", "", "ssl full chain path")
	fs.StringVar(&o.sslPrivateKey, "ssl-private-key", "", "ssl private key path")
	fs.BoolVar(&o.generateSSL, "generate-ssl", false, "generate letsencrypt certificate")
	fs.StringVar(&o.email, "email", "", "email for letsencrypt")
	fs.BoolVar(&o.agreeTOS, "agree-tos", false, "let's encrypt terms of service agreement")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	// A stray argument such as the "true" in "-generate-ssl true" stops flag
	// parsing, silently dropping every flag after it.
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q (boolean flags take no separate value: use -flag or -flag=false)", fs.Arg(0))
	}

	o.servers = splitServers(servers)
	if err := o.validate(); err != nil {
		return nil, err
	}

	if o.generateSSL {
		o.sslFullChain = filepath.Join(letsEncryptLiveDir, o.servers[0], "fullchain.pem")
		o.sslPrivateKey = filepath.Join(letsEncryptLiveDir, o.servers[0], "privkey.pem")
	}

	return &o, nil
}

func (o *options) validate() error {
	if len(o.servers) == 0 {
		return errors.New("servers flag must not be empty")
	}
	if o.proxyPass == "" && o.localDir == "" {
		return errors.New("proxy pass or local dir not provided")
	}
	if o.proxyPass != "" && o.localDir != "" {
		return errors.New("select one of the proxy pass or local dir")
	}
	if err := checkPrefix(o.proxyPass); err != nil {
		return err
	}

	if !o.generateSSL {
		if o.sslFullChain == "" || o.sslPrivateKey == "" {
			return errors.New("ssl full chain and private key must be not empty, or generate ssl flag enabled")
		}
		return nil
	}
	if o.email == "" {
		return errors.New("you need to determine email for using letsencrypt")
	}
	if !o.agreeTOS {
		return errors.New("you need to agree letsencrypt tos")
	}
	return nil
}

// splitServers splits a comma-separated list, trimming blanks and dropping
// empty entries.
func splitServers(list string) []string {
	var servers []string
	for srv := range strings.SplitSeq(list, ",") {
		if srv = strings.TrimSpace(srv); srv != "" {
			servers = append(servers, srv)
		}
	}
	return servers
}

func checkPrefix(proxyPass string) error {
	if proxyPass == "" {
		return nil
	}

	if strings.HasPrefix(proxyPass, "http://") ||
		strings.HasPrefix(proxyPass, "https://") {
		return nil
	}

	return errors.New("proxy_pass must contain http:// or https:// prefix, got " + proxyPass)
}
