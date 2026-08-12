BINARY_NAME := repo-qa-agent
BUILD_DIR   := bin

# Overridable defaults: `make chat MODEL=gemini-2.5-pro REPO=../some-project`
MODEL ?= gemini-2.5-flash
REPO  ?= .

.PHONY: all build chat run ask tidy fmt vet test clean check-env completion

all: build

## tidy: resolve and download Go module dependencies (requires internet access)
tidy:
	go mod tidy

## build: compile the agent binary into bin/
build: tidy
	mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY_NAME) .

## chat: build and start the interactive REPL against REPO using MODEL
chat: build check-env
	./$(BUILD_DIR)/$(BINARY_NAME) chat --repo $(REPO) --model $(MODEL)

## run: alias for chat, kept for convenience
run: chat

## ask: build and ask a single question, e.g. `make ask Q="what does main.go do?"`
ask: build check-env
	./$(BUILD_DIR)/$(BINARY_NAME) ask "$(Q)" --repo $(REPO) --model $(MODEL)

## check-env: verify a Gemini API key is available (in the env or a .env file)
check-env:
	@if [ -z "$$GEMINI_API_KEY" ] && [ ! -f .env ]; then \
		echo "No GEMINI_API_KEY found in the environment and no .env file exists."; \
		echo "Copy .env.example to .env and add your key, or export GEMINI_API_KEY directly."; \
		echo "Get a key at https://aistudio.google.com/apikey"; \
		exit 1; \
	fi

## completion: print shell completion setup instructions (Cobra ships bash/zsh/fish/powershell)
completion: build
	@echo "Run one of the following to enable shell completion:"
	@echo "  source <(./$(BUILD_DIR)/$(BINARY_NAME) completion bash)"
	@echo "  ./$(BUILD_DIR)/$(BINARY_NAME) completion zsh > \"\$${fpath[1]}/_$(BINARY_NAME)\""
	@echo "  ./$(BUILD_DIR)/$(BINARY_NAME) completion fish | source"

## fmt: format Go source
fmt:
	go fmt ./...

## vet: run go vet static checks
vet:
	go vet ./...

## test: run unit tests
test:
	go test ./...

## clean: remove build artifacts
clean:
	rm -rf $(BUILD_DIR)
