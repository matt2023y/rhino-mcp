.DEFAULT_GOAL := help
DOTNET ?= dotnet
UPX ?= upx
UPX_FLAGS ?= --best
DITTO ?= ditto
MACOS_BIN_DIR ?= .build/macos
YAK ?= $(CURDIR)/yak
YAK_PLATFORM ?= any
YAK_DOTNET_ROOT ?= $(if $(DOTNET_ROOT),$(DOTNET_ROOT),$(shell $(DOTNET) --list-runtimes 2>/dev/null | sed -n 's|^Microsoft.NETCore.App 8\.[^[]*\[\(.*\)/shared/Microsoft.NETCore.App\]$$|\1|p' | head -n 1))
.PHONY: control test-workflow test-live doctor check-packages test-race help build build-windows build-macos compress-macos test check plugin plugin-test config server package package-windows package-macos package-plugin package-assemble-windows package-assemble-macos

help:
	@echo "build / build-windows (UPX); build-macos (macOS arm64 + APFS compression); compress-macos MACOS_BIN_DIR=/path/to/bin; package: both platforms; check-packages: verify current ZIPs; package-windows; package-macos; package-plugin: rebuild RHP and Yak; package-assemble-windows / package-assemble-macos: package existing builds; test; test-race; test-live (requires Rhino); test-workflow; control MODEL=name ACTION=status [SECONDS_PER_STEP=0.3]; check: tests, vet and plugin build; plugin; plugin-test; config; doctor; server"

build: build-windows build-macos plugin

build-windows: export GOOS=windows
build-windows: export GOARCH=amd64
build-windows: export CGO_ENABLED=0
build-windows:
	go build -trimpath -ldflags="-s -w" -o .build/windows/rhino-mcp-server.exe ./cmd/rhino-mcp-server
	go build -trimpath -ldflags="-s -w" -o .build/windows/rhino-tool.exe ./cmd/rhino-tool
	$(UPX) $(UPX_FLAGS) .build/windows/rhino-mcp-server.exe .build/windows/rhino-tool.exe

build-macos: export GOOS=darwin
build-macos: export CGO_ENABLED=0
build-macos:
	mkdir -p .build/macos
	rm -f .build/macos/rhino-mcp-server .build/macos/rhino-tool
	GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o .build/macos/rhino-mcp-server ./cmd/rhino-mcp-server
	GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o .build/macos/rhino-tool ./cmd/rhino-tool
	codesign --force --sign - .build/macos/rhino-mcp-server .build/macos/rhino-tool
	$(MAKE) compress-macos MACOS_BIN_DIR=.build/macos

# Store the Mach-O files using APFS/HFS+ transparent compression when supported.
compress-macos:
	@set -eu; \
	dir="$(abspath $(MACOS_BIN_DIR))"; \
	stage=$$(mktemp -d "$$dir/.compress.XXXXXX"); \
	trap 'rmdir "$$stage" 2>/dev/null || true' EXIT; \
	for name in rhino-mcp-server rhino-tool; do \
		binary="$$dir/$$name"; \
		$(DITTO) --hfsCompression "$$binary" "$$stage/$$name"; \
		mv -f "$$stage/$$name" "$$binary"; \
		if /bin/ls -lO "$$binary" | /usr/bin/grep -q ' compressed '; then \
			echo "APFS/HFS+ compressed: $$binary"; \
		else \
			echo "Filesystem compression unavailable: $$binary" >&2; \
		fi; \
	done

test:
	go test ./...

test-workflow:
	go test -count=1 -v -run 'Test(Workflow|BuildControls|ComponentSnapshot|DraftAndSequence|LinkedRoundoff|StructuredRollback|VisibleStepIntervals)' ./internal/rhino

ACTION ?= status
control:
	@test -n "$(MODEL)" || { echo "Set MODEL to the project name"; exit 1; }
	go run ./cmd/rhino-tool control "$(MODEL)" "$(ACTION)" $(if $(SECONDS_PER_STEP),"$(SECONDS_PER_STEP)")

test-live:
	go test -tags=rhinolive -count=1 -run '^TestLiveRhino$$' -v ./internal/rhino

test-race:
	go test -race ./...

check: test plugin-test plugin
	go vet ./...

doctor:
	go run ./cmd/rhino-tool doctor

config:
	go run ./cmd/rhino-tool config

server:
	go run ./cmd/rhino-mcp-server

plugin:
	$(DOTNET) build plugin/RhinoMcpPlugin.csproj -c Release

plugin-test:
	$(DOTNET) run --project plugin/tests/ConfigTests.csproj

package-plugin: plugin
	@set -eu; \
	mkdir -p .build dist/yak; \
	stage=$$(mktemp -d "$(CURDIR)/.build/yak.XXXXXX"); \
	trap 'rm -rf "$$stage"' EXIT; \
	cp plugin/manifest.yml plugin/bin/Release/net7.0/RhinoMcpPlugin.rhp plugin/bin/Release/net7.0/RhinoMcpPlugin.deps.json "$$stage/"; \
	cd "$$stage"; \
	$(if $(YAK_DOTNET_ROOT),DOTNET_ROOT="$(YAK_DOTNET_ROOT)") "$(abspath $(YAK))" build --platform "$(YAK_PLATFORM)"; \
	cp ./*.yak "$(CURDIR)/dist/yak/"; \
	rm -rf "$(CURDIR)/.build/yak-package"; \
	mkdir -p "$(CURDIR)/.build/yak-package"; \
	cp ./*.yak "$(CURDIR)/.build/yak-package/"

package:  package-plugin package-windows package-macos

package-windows: build-windows package-plugin
	$(MAKE) package-assemble-windows

package-macos: build-macos package-plugin
	$(MAKE) package-assemble-macos

# Explicit file list: never copy local credentials, model logs or caches.
# Finish staging and ZIP creation before replacing previously published outputs.
package-assemble-windows package-assemble-macos:
	@set -eu; \
	platform="$(@:package-assemble-%=%)"; \
	skill=rhino-mcp-modeling; \
	case "$$platform" in \
		windows) ext=.exe; archive="$$skill-windows-amd64.zip" ;; \
		macos) ext=; archive="$$skill-macos-arm64.zip" ;; \
	esac; \
	set -- .build/yak-package/*.yak; \
	if [ "$$#" -ne 1 ] || [ ! -f "$$1" ]; then \
		echo 'Expected one current Yak package in .build/yak-package; run make package-plugin first' >&2; exit 1; \
	fi; \
	yak="$$1"; \
	for source in "skills/$$skill/SKILL.md" "skills/$$skill/scripts/inspect.py" \
		".build/$$platform/rhino-mcp-server$$ext" ".build/$$platform/rhino-tool$$ext" \
		.env.example "skills/$$skill/models-logs/.gitkeep"; do \
		if [ ! -f "$$source" ]; then echo "Missing package file: $$source" >&2; exit 1; fi; \
	done; \
	dist="$(CURDIR)/dist/$$platform"; \
	mkdir -p "$$dist"; \
	stage=$$(mktemp -d "$$dist/.package-XXXXXX"); \
	trap 'rm -rf "$$stage"' EXIT; \
	mkdir -p "$$stage/$$skill/bin" "$$stage/$$skill/scripts" "$$stage/$$skill/models-logs"; \
	cp -p "skills/$$skill/SKILL.md" .env.example "$$stage/$$skill/"; \
	cp -p "skills/$$skill/scripts/inspect.py" "$$stage/$$skill/scripts/"; \
	cp -p "skills/$$skill/models-logs/.gitkeep" "$$stage/$$skill/models-logs/"; \
	if [ "$$platform" = macos ]; then \
		$(DITTO) --hfsCompression .build/macos/rhino-mcp-server "$$stage/$$skill/bin/rhino-mcp-server"; \
		$(DITTO) --hfsCompression .build/macos/rhino-tool "$$stage/$$skill/bin/rhino-tool"; \
		cp -p "$$yak" "$$stage/$$skill/bin/"; \
		chmod 755 "$$stage/$$skill/bin/rhino-mcp-server" "$$stage/$$skill/bin/rhino-tool"; \
	else \
		cp -p ".build/$$platform/rhino-mcp-server$$ext" ".build/$$platform/rhino-tool$$ext" "$$yak" "$$stage/$$skill/bin/"; \
	fi; \
	(cd "$$stage" && zip -q -X "$$archive" \
		"$$skill/SKILL.md" "$$skill/scripts/inspect.py" \
		"$$skill/bin/rhino-mcp-server$$ext" "$$skill/bin/rhino-tool$$ext" \
		"$$skill/.env.example" "$$skill/models-logs/.gitkeep" "$$skill/bin/$${yak##*/}"); \
	rm -rf "$$dist/$$skill"; \
	mv "$$stage/$$skill" "$$dist/$$skill"; \
	mv -f "$$stage/$$archive" "$$dist/$$archive"; \
	echo "Skill: dist/$$platform/$$skill"; \
	echo "ZIP:   dist/$$platform/$$archive"

# Validate published archives without connecting to Rhino or extracting user data.
check-packages:
	@set -eu; \
	set -- .build/yak-package/*.yak; \
	test "$$#" -eq 1 && test -f "$$1" || { echo "Run make package first" >&2; exit 1; }; \
	yak="$$1"; skill=rhino-mcp-modeling; \
	for target in windows-amd64 macos-arm64; do \
		platform=$${target%-*}; zip="dist/$$platform/$$skill-$$target.zip"; \
		unzip -tq "$$zip"; \
		test "$$(unzip -Z1 "$$zip" | wc -l)" -eq 7; \
		for file in SKILL.md scripts/inspect.py; do \
			unzip -p "$$zip" "$$skill/$$file" | cmp - "skills/$$skill/$$file"; \
		done; \
		unzip -p "$$zip" "$$skill/bin/$${yak##*/}" | cmp - "$$yak"; \
		ext=""; if test "$$platform" = windows; then ext=.exe; fi; \
		for name in rhino-mcp-server rhino-tool; do \
			unzip -p "$$zip" "$$skill/bin/$$name$$ext" | cmp - ".build/$$platform/$$name$$ext"; \
		done; \
	done
