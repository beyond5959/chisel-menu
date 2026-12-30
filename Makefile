export CGO_ENABLED := 0
check_tags := mygo_nowebview,fixture,smoke

.PHONY: build dmg preview test client-test job-test smoke-test relaunch-test fmt vet lint

build:
	./build.sh

dmg preview test client-test job-test:
	./build.sh $@

smoke-test:
	./scripts/demo.sh test

relaunch-test: build
	CHISEL_TEST_RELAUNCH=1 go test -count=1 -tags mygo_nowebview -run '^TestNativeRelaunch$$' ./internal/macos

fmt:
	gofmt -s -w cmd internal

vet:
	go vet -tags $(check_tags) ./...

lint: vet
	@test -z "$$(gofmt -s -l cmd internal)" || { gofmt -s -l cmd internal; exit 1; }
	@imports="$$(go list -tags $(check_tags) -f '{{.ImportPath}} {{.Imports}} {{.TestImports}} {{.XTestImports}}' ./...)" && \
	if printf '%s\n' "$$imports" | grep -F 'github.com/ebitengine/purego' | grep -v '^github\.com/beyond5959/chisel-menu/internal/macos '; then \
		echo "Only internal/macos may import purego directly" >&2; exit 1; fi
	@if command -v golangci-lint >/dev/null; then golangci-lint run ./...; \
	else echo "Skipping optional golangci-lint checks (tool unavailable)"; fi
