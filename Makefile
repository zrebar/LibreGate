APP_NAME := libregate
VERSION  := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS  := -s -w -X main.Version=$(VERSION)
BUILD_DIR := dist

.PHONY: all build run test vet fmt clean install-linux help

all: build

help: ## Show available make targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

build: ## Build the LibreGate binary into dist/
	@mkdir -p $(BUILD_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME) ./cmd/libregate

run: ## Run LibreGate directly via go run
	go run -ldflags "$(LDFLAGS)" ./cmd/libregate

test: ## Run all unit tests with race detector
	go test -race -v ./...

vet: ## Run go vet static analysis
	go vet ./...

fmt: ## Format all Go source files
	gofmt -s -w .

check: fmt vet test ## Run formatting, static analysis, and tests

clean: ## Remove build artifacts
	rm -rf $(BUILD_DIR) $(APP_NAME)

install-linux: build ## Install binary, icon, and .desktop launcher for current user on Linux
	install -Dm755 $(BUILD_DIR)/$(APP_NAME) $(HOME)/.local/bin/$(APP_NAME)
	install -Dm644 assets/icon.png $(HOME)/.local/share/icons/hicolor/256x256/apps/libregate.png
	@mkdir -p $(HOME)/.local/share/applications
	@printf '[Desktop Entry]\nType=Application\nName=LibreGate\nComment=Free & Open Source VPN Client for VPN Gate\nExec=%s/.local/bin/%s\nIcon=libregate\nTerminal=false\nCategories=Network;Security;\n' "$(HOME)" "$(APP_NAME)" > $(HOME)/.local/share/applications/libregate.desktop
	@echo "Installed LibreGate to $(HOME)/.local/bin/$(APP_NAME)"
