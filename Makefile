# make          build the web UI and ./swarble, with the UI and templates inside
# make run      build the web UI and run Swarble in this terminal (swarble serve),
#               at http://localhost:7711 with its data in ~/.swarble-dev, apart
#               from the Swarble you use (DEV_ADDR and DEV_DATA change them)
# make install  build, then install swarble on this Mac: the swarble command in
#               ~/.local/bin, and a background service (swarble install)
# make test     go vet, the Go tests, the UI's type check, and the check that
#               the UI's text is in its language catalogs (web/src/i18n)
# make linux    build swarble-linux-amd64 and swarble-linux-arm64, for servers:
#               install.sh --binary installs one
# make mac      build swarble-darwin-arm64 and swarble-darwin-amd64
# make docker   build the Docker image from the source, swarble:$(VERSION); compose.yaml runs the published swarblehq/swarble
#
# VERSION names the build (swarble version); a release sets it to its tag.

VERSION ?= dev
DEV_ADDR ?= 127.0.0.1:7711
DEV_DATA ?= $(HOME)/.swarble-dev
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: all web run install test linux mac docker

all: web
	go build $(LDFLAGS) -o swarble .

web:
	cd web && npm ci --no-audit --no-fund && npm run build

run: web
	go run . serve -addr "$(DEV_ADDR)" -data "$(DEV_DATA)" -files "$(DEV_DATA)/files"

install: all
	./swarble install

test:
	go vet ./...
	go test ./...
	cd web && npm ci --no-audit --no-fund && npm run typecheck && npm run i18n:check

# SQLite is pure Go, so Swarble cross-compiles without cgo.
linux: web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath $(LDFLAGS) -o swarble-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath $(LDFLAGS) -o swarble-linux-arm64 .

mac: web
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath $(LDFLAGS) -o swarble-darwin-arm64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath $(LDFLAGS) -o swarble-darwin-amd64 .

# The image's version is what git describe says, unless VERSION is given.
docker:
	docker build --build-arg SWARBLE_FROM=source $(if $(filter-out file,$(origin VERSION)),--build-arg VERSION=$(VERSION)) -t swarble:$(VERSION) .
