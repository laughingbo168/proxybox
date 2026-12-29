BINARY := proxybox
BINDIR := bin

.PHONY: build build-all vet test clean \
        build-linux-amd64 build-linux-arm64 \
        build-darwin-amd64 build-darwin-arm64 \
        build-windows-amd64

# 本机架构编译
build:
	@mkdir -p $(BINDIR)
	go build -trimpath -o $(BINDIR)/$(BINARY) ./cmd/proxybox
	@echo "构建完成: $(BINDIR)/$(BINARY)"

# 交叉编译（Linux）
build-linux-amd64:
	@mkdir -p $(BINDIR)
	GOOS=linux GOARCH=amd64 go build -trimpath -o $(BINDIR)/$(BINARY)-linux-amd64 ./cmd/proxybox

build-linux-arm64:
	@mkdir -p $(BINDIR)
	GOOS=linux GOARCH=arm64 go build -trimpath -o $(BINDIR)/$(BINARY)-linux-arm64 ./cmd/proxybox

# 交叉编译（macOS）
build-darwin-amd64:
	@mkdir -p $(BINDIR)
	GOOS=darwin GOARCH=amd64 go build -trimpath -o $(BINDIR)/$(BINARY)-darwin-amd64 ./cmd/proxybox

build-darwin-arm64:
	@mkdir -p $(BINDIR)
	GOOS=darwin GOARCH=arm64 go build -trimpath -o $(BINDIR)/$(BINARY)-darwin-arm64 ./cmd/proxybox

# 交叉编译（Windows）
build-windows-amd64:
	@mkdir -p $(BINDIR)
	GOOS=windows GOARCH=amd64 go build -trimpath -o $(BINDIR)/$(BINARY)-windows-amd64.exe ./cmd/proxybox

# 全平台交叉编译
build-all: build-linux-amd64 build-linux-arm64 build-darwin-amd64 build-darwin-arm64 build-windows-amd64
	@echo "全部平台构建完成: $(BINDIR)/"

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -rf $(BINDIR)
