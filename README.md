# Nginx config generator (nginx-ssl-confgen)

[![CI](https://github.com/tochk/nginx-ssl-confgen/actions/workflows/ci.yml/badge.svg)](https://github.com/tochk/nginx-ssl-confgen/actions/workflows/ci.yml)

Simple nginx config generator with let's encrypt support

## Prerequisites

- nginx
- certbot (if you want to use let's encrypt certificate generation)
- python3-certbot-nginx (if you want to use let's encrypt certificate generation)

### Ubuntu server installation

```shell
apt-get update
apt-get install nginx certbot python3-certbot-nginx
```

## Installation

Go to releases page and download `deb` package.

## Usage

```
Usage of nginx-ssl-confgen:
  -agree-tos
        let's encrypt terms of service agreement
  -email string
        email for letsencrypt
  -generate-ssl
        generate letsencrypt certificate
  -local-dir string
        http files directory
  -nginx-conf-dir string
        nginx sites available directory (default "/etc/nginx/sites-available/")
  -nginx-conf-dir-enabled string
        nginx sites enabled directory (default "/etc/nginx/sites-enabled/")
  -proxy-pass string
        proxy pass server
  -servers string
        comma-separated domains list
  -ssl-full-chain string
        ssl full chain path
  -ssl-private-key string
        ssl private key path
```

Example (with let's encrypt certificate and proxy pass):
```shell
nginx-ssl-confgen -servers=example.com -proxy-pass=http://localhost:8080 -generate-ssl -email=me@example.com -agree-tos
```

### Crontab setup (for certbot renewal)

If your certbot package does not have `certbot.timer`, add the following line to the crontab for automatic certificate renewal:

```cronexp
0 6 * * * certbot renew
```

## Building

### Prerequisites

- go 1.26 or newer
- dpkg-deb (for deb packages)

### Building binary

```shell
make build-amd64 # amd64 binary
```
OR
```shell
make build-arm64 # arm64 binary
```

### Building deb package

```shell
make build-deb-amd64 # amd64 deb package
```
OR
```shell
make build-deb-arm64 # arm64 deb package
```

Binaries and packages are written to `bin/`.

## Development

```shell
make test # unit tests
make lint # golangci-lint v2, configured in .golangci.yml
make fmt  # format code
```

Generated configs are compared with the golden files in
`internal/app/templates/testdata`; after an intended template change, refresh
them with `go test ./internal/app/templates/ -update`.

To also check the generated configs with a real `nginx -t`, point `NGINX_BIN`
at an nginx binary. `nginx -t` binds ports 80 and 443, so either lower
`net.ipv4.ip_unprivileged_port_start` or run the test in a user namespace:

```shell
NGINX_BIN=$(command -v nginx) unshare -rn go test ./internal/app/templates/
```

CI (`.github/workflows/ci.yml`) runs the tests, including the nginx check, on
the two supported Go releases, runs the linter, and builds the binaries and deb
packages.

# TODO

- [x] Tests
- [x] Linters
- [ ] RPM builds