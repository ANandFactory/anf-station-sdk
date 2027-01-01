# anf-station-sdk
#
#   make test        Run tests + vet
#   make build       Build all station binaries
#   make mirror      Push to GitHub mirror
#   make help        Show all targets

.DEFAULT_GOAL := help

.PHONY: help test vet build mirror

help: ## Show all targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

test: vet ## Run all tests
	go test ./...
	@echo ""
	@echo "═══ All tests passed ═══"

vet: ## Run go vet
	go vet ./...

build: ## Build station binaries
	go build ./...

mirror: ## Push to GitHub mirror
	ssh vps 'cd ~/git/anf-station-sdk.git && git push github main --tags' 2>&1
	@echo "✓ Mirrored to github.com/ANandFactory/anf-station-sdk"
