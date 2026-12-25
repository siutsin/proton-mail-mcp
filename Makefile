.PHONY: lint-markdown
lint-markdown: ## Check Markdown files with rumdl
	@echo "Checking Markdown files..."
	@rumdl check --no-cache .

.PHONY: lint-zizmor
lint-zizmor: ## Run zizmor audit on workflows
	@echo "Running zizmor audit..."
	@zizmor --strict-collection --min-severity high .

.PHONY: lint-yaml
lint-yaml: ## Check YAML files with ryl
	@echo "Checking YAML files..."
	@ryl check --strict .

.PHONY: lint-docker
lint-docker: ## Check the Dockerfiles with hadolint
	@echo "Checking Dockerfile..."
	@command -v hadolint >/dev/null 2>&1 || { echo "hadolint is required; install it before running make test"; exit 1; }
	@hadolint Dockerfile bridge/Dockerfile
	@echo "Dockerfile linting passed!"

.PHONY: lint-go
lint-go: ## Check Go code with golangci-lint
	@echo "Checking Go code..."
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint is required; run mise install"; exit 1; }
	@golangci-lint run ./...
	@echo "Go linting passed!"

.PHONY: test-go
test-go: ## Test Go code
	@echo "Testing Go code..."
	@go test -race ./...
	@echo "Go tests passed!"

.PHONY: test
test: lint-markdown lint-yaml lint-docker lint-zizmor lint-go test-go
	@echo "All validation and quality checks passed!"
