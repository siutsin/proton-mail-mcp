# Empty until the code arrives. The Go and Dockerfile targets skip only
# while no such file exists. Remove these guards with the code move.
GO_FILES := $(shell find . -name go.mod -o -name '*.go')
DOCKERFILES := $(shell find . -name Dockerfile)

.PHONY: lint-markdown
lint-markdown: ## Check Markdown files with markdownlint
	@echo "Checking Markdown files..."
	@command -v markdownlint >/dev/null 2>&1 || { echo "markdownlint is required; install it before running make test"; exit 1; }
	@markdownlint "**/*.md" --ignore node_modules/
	@echo "Markdown linting passed!"

.PHONY: lint-zizmor
lint-zizmor: ## Run zizmor audit on workflows
	@echo "Running zizmor audit..."
	@zizmor --strict-collection --min-severity high .

.PHONY: lint-yaml
lint-yaml: ## Check YAML files with yamllint
	@echo "Checking YAML files..."
	@command -v yamllint >/dev/null 2>&1 || { echo "yamllint is required; install it before running make test"; exit 1; }
	@yamllint .github/workflows/
	@echo "YAML linting passed!"

.PHONY: lint-docker
lint-docker: ## Check Dockerfiles with hadolint
ifeq ($(DOCKERFILES),)
	@echo "No Dockerfile yet, skipping hadolint"
else
	@echo "Checking Dockerfiles..."
	@command -v hadolint >/dev/null 2>&1 || { echo "hadolint is required; install it before running make test"; exit 1; }
	@hadolint $(DOCKERFILES)
	@echo "Dockerfile linting passed!"
endif

.PHONY: lint-go
lint-go: ## Check Go code with golangci-lint
ifeq ($(GO_FILES),)
	@echo "No Go code yet, skipping golangci-lint"
else
	@echo "Checking Go code..."
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint is required; run mise install"; exit 1; }
	@golangci-lint run ./...
	@echo "Go linting passed!"
endif

.PHONY: test-go
test-go: ## Test Go code
ifeq ($(GO_FILES),)
	@echo "No Go code yet, skipping go test"
else
	@echo "Testing Go code..."
	@go test -race ./...
	@echo "Go tests passed!"
endif

.PHONY: test
test: lint-markdown lint-yaml lint-docker lint-zizmor lint-go test-go
	@echo "All validation and quality checks passed!"
