.DEFAULT_GOAL := build

.PHONY: build test vet e2e dist site-demo

# Release platforms. The plugin launcher downloads <name>-<os>-<arch> for each.
PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64

build:
	mkdir -p bin
	version_output=$$(go run ./cmd/takk --version) && go build -o "bin/$${version_output%% *}" ./cmd/takk

# Rewrite the product site's changelog page from CHANGELOG.md.
.PHONY: site-changelog
site-changelog:
	go test ./internal/changelog -run TestSitePage -count=1 -args -update

test:
	go test ./...

vet:
	go vet ./...

e2e:
	node --test e2e/markup.test.cjs
	go test -tags=e2e -count=1 -v -timeout 30m ./e2e ./cmd/takk

# Release binaries and checksums for VERSION, such as make dist VERSION=v1.2.0.
dist:
	@case "$(VERSION)" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo 'Set VERSION, such as make dist VERSION=v1.2.0' >&2; exit 2 ;; esac
	rm -rf dist
	mkdir -p dist
	version_output=$$(go run ./cmd/takk --version) && name=$${version_output%% *} && \
	for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath \
			-ldflags "-s -w -X github.com/argus-foundry/takk/embed.Version=$(VERSION)" \
			-o "dist/$$name-$$os-$$arch" ./cmd/takk || exit 1; \
	done
	cd dist && sums=$$(if command -v sha256sum >/dev/null 2>&1; then sha256sum -- *; else shasum -a 256 -- *; fi) && \
		printf '%s\n' "$$sums" > checksums.txt

# Refresh the product site's board demo (docs/site/demo) from the current Decide page.
site-demo:
	go test ./internal/api -run TestSiteDemo -count=1 -args -update-site-demo
