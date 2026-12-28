ORGLINT := github.com/waasi/waasi-stack/golint-rules/cmd/orglint@v0.4.0

.PHONY: lint verify

lint:
	@if [ -z "$$(find . -name '*.go' -not -path './vendor/*' -print -quit)" ]; then \
		echo "lint: no .go files yet, nothing to check"; \
	else \
		golangci-lint run ./... && go run ./cmd/fibrillint ./... && go run $(ORGLINT) ./...; \
	fi

verify:
	@if [ -f verify/verify.sh ]; then \
		./verify/verify.sh; \
	else \
		echo "verify/verify.sh not found: write verify/verify.sh for this project" >&2; \
		exit 1; \
	fi
