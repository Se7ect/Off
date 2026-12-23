VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo dev)
ZIP      = off-$(VERSION)-windows-amd64.zip
GOFILES  = $(wildcard *.go)

.PHONY: all build release clean

all: build

rsrc_windows_amd64.syso: app.manifest app.ico
	go run github.com/akavel/rsrc@latest -manifest app.manifest -ico app.ico -arch amd64 -o $@

off.exe: rsrc_windows_amd64.syso $(GOFILES) go.mod go.sum
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o $@ .

build: off.exe

$(ZIP): off.exe
	python3 -c "import zipfile; zipfile.ZipFile('$(ZIP)', 'w', zipfile.ZIP_DEFLATED).write('off.exe')"

release: $(ZIP)
	@echo "OK: $(ZIP)"

clean:
	rm -f off.exe rsrc_windows_amd64.syso $(ZIP)