.DEFAULT_GOAL := build

BINARY := dist/coding-agents-meter
CMD := ./cmd/coding-agents-meter
DIST_DIR := dist

.PHONY: build all test clean

build:
	mkdir -p bin
	go build -o $(BINARY) $(CMD)

all:
	mkdir -p $(DIST_DIR)
	@set -e; \
	for os in darwin linux windows; do \
		for arch in 386 amd64 arm64; do \
			pair="$$os/$$arch"; \
			if ! go tool dist list | grep -qx "$$pair"; then \
				continue; \
			fi; \
			ext=""; \
			if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
			out="$(DIST_DIR)/coding-agents-meter-$$os-$$arch$$ext"; \
			echo "Building $$pair -> $$out"; \
			GOOS="$$os" GOARCH="$$arch" go build -o "$$out" $(CMD); \
		done; \
	done

test:
	go test ./...

clean:
	rm -rf $(DIST_DIR)
