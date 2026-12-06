APP_NAME  := libregate
APP_ID    := io.github.zrebar.libregate
VERSION   := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
CLEAN_VER := $(patsubst v%,%,$(VERSION))
LDFLAGS   := -s -w -X main.Version=$(VERSION)
BUILD_DIR := dist
GOARCH    := $(shell go env GOARCH)
UNAME_M   := $(shell uname -m)

.PHONY: all build run test vet fmt check clean install-linux uninstall-linux install-polkit uninstall-polkit package-linux package-flatpak package-macos help

all: build

help: ## Show available make targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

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

install-linux: build ## Install binary, icons, AppStream metadata, and .desktop launcher for current user on Linux
	install -Dm755 $(BUILD_DIR)/$(APP_NAME) $(HOME)/.local/bin/$(APP_NAME)
	@for sz in 16 32 48 64 128 256 512; do \
		install -Dm644 assets/icon-$$sz.png $(HOME)/.local/share/icons/hicolor/$${sz}x$${sz}/apps/$(APP_ID).png; \
	done
	install -Dm644 assets/icon.svg $(HOME)/.local/share/icons/hicolor/scalable/apps/$(APP_ID).svg
	install -Dm644 packaging/linux/$(APP_ID).metainfo.xml $(HOME)/.local/share/metainfo/$(APP_ID).metainfo.xml
	@mkdir -p $(HOME)/.local/share/applications
	sed 's|^Exec=.*|Exec=$(HOME)/.local/bin/$(APP_NAME)|' packaging/linux/$(APP_ID).desktop > $(HOME)/.local/share/applications/$(APP_ID).desktop
	@echo "Installed LibreGate to $(HOME)/.local/bin/$(APP_NAME)"

uninstall-linux: ## Remove user-local Linux installation
	rm -f $(HOME)/.local/bin/$(APP_NAME)
	rm -f $(HOME)/.local/share/applications/$(APP_ID).desktop
	rm -f $(HOME)/.local/share/applications/$(APP_NAME).desktop
	rm -f $(HOME)/.local/share/metainfo/$(APP_ID).metainfo.xml
	@for sz in 16 32 48 64 128 256 512; do \
		rm -f $(HOME)/.local/share/icons/hicolor/$${sz}x$${sz}/apps/$(APP_ID).png; \
	done
	rm -f $(HOME)/.local/share/icons/hicolor/scalable/apps/$(APP_ID).svg
	@echo "Uninstalled LibreGate from $(HOME)/.local"

install-polkit: ## Install optional Linux Polkit rule for passwordless OpenVPN relay switching (requires sudo)
	sudo install -Dm644 packaging/linux/90-libregate-openvpn.rules /etc/polkit-1/rules.d/90-libregate-openvpn.rules
	@echo "Installed Polkit rule to /etc/polkit-1/rules.d/90-libregate-openvpn.rules"

uninstall-polkit: ## Remove optional Linux Polkit rule (requires sudo)
	sudo rm -f /etc/polkit-1/rules.d/90-libregate-openvpn.rules
	@echo "Removed Polkit rule"

package-linux: build ## Build Linux AppImage and (if nfpm is installed) .deb, .rpm, .pkg.tar.zst, .apk
	./packaging/linux/build-appimage.sh $(BUILD_DIR)/$(APP_NAME) $(VERSION) $(UNAME_M) $(BUILD_DIR)
	@if command -v nfpm >/dev/null 2>&1; then \
		for fmt in deb rpm archlinux apk; do \
			ext="$$fmt"; \
			[ "$$fmt" = "archlinux" ] && ext="pkg.tar.zst"; \
			VERSION="$(CLEAN_VER)" ARCH="$(GOARCH)" BINARY_PATH="./$(BUILD_DIR)/$(APP_NAME)" \
				nfpm pkg --config packaging/linux/nfpm.yaml --packager "$$fmt" \
				--target "$(BUILD_DIR)/$(APP_NAME)-$(VERSION)-linux-$(GOARCH).$$ext"; \
		done; \
	else \
		echo "Note: install nfpm (go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest) to also build .deb/.rpm/.pkg.tar.zst/.apk"; \
	fi

package-flatpak: build ## Build single-file .flatpak bundle into dist/
	./packaging/flatpak/build-flatpak.sh $(BUILD_DIR)/$(APP_NAME) $(VERSION) $(UNAME_M) $(BUILD_DIR)

package-macos: ## Build macOS Universal .app, .dmg, .pkg, and .app.zip into dist/ (run on macOS)
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOARCH=arm64 CGO_CFLAGS="-arch arm64" CGO_LDFLAGS="-arch arm64" \
		go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-arm64 ./cmd/libregate
	CGO_ENABLED=1 GOARCH=amd64 CGO_CFLAGS="-arch x86_64" CGO_LDFLAGS="-arch x86_64" \
		go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-amd64 ./cmd/libregate
	./packaging/macos/build-macos.sh $(VERSION) $(BUILD_DIR)/$(APP_NAME)-arm64 $(BUILD_DIR)/$(APP_NAME)-amd64 $(BUILD_DIR)
