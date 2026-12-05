GREEN  := $(shell tput -Txterm setaf 2 2>/dev/null)
YELLOW := $(shell tput -Txterm setaf 3 2>/dev/null)
WHITE  := $(shell tput -Txterm setaf 7 2>/dev/null)
CYAN   := $(shell tput -Txterm setaf 6 2>/dev/null)
RESET  := $(shell tput -Txterm sgr0 2>/dev/null)

SERVICE_NAME ?= payment-service

.PHONY: watch-prepare watch build test vet docker-compose docker-build docker-push

## Live reload:
watch-prepare: ## Install the tools required for the watch command
	curl -sSfL https://raw.githubusercontent.com/air-verse/air/master/install.sh | sh

watch: ## Run the service with hot reload
	bin/air

## Build & Test:
build: ## Build the service
	go build -o $(SERVICE_NAME)

vet: ## Run go vet
	go vet ./...

test: ## Run unit tests
	go test -v -count=1 ./...

## Docker:
DOCKER_USER ?=

docker-compose: ## Start the service in docker
	@if [ -f config.json ]; then \
		docker compose -f docker-compose.yaml -f docker-compose.local.yaml up -d --build --force-recreate; \
	else \
		docker compose up -d --build --force-recreate; \
	fi

docker-build: ## Build the Docker image with a specified tag
	@echo "$(CYAN)Building Docker image...$(RESET)"
	@if [ -z "$(DOCKER_USER)" ]; then \
		echo "$(YELLOW)Error: Please specify the 'DOCKER_USER' parameter, e.g., make docker-build DOCKER_USER=myuser tag=1.0.0$(RESET)"; \
		exit 1; \
	fi
	@if [ -z "$(tag)" ]; then \
		echo "$(YELLOW)Error: Please specify the 'tag' parameter, e.g., make docker-build DOCKER_USER=myuser tag=1.0.0$(RESET)"; \
		exit 1; \
	fi
	docker build --platform linux/amd64 -t $(DOCKER_USER)/$(SERVICE_NAME):$(tag) .
	@echo "$(GREEN)Docker image built with tag '$(tag)'$(RESET)"

docker-push: ## Push the Docker image with a specified tag
	@echo "$(CYAN)Pushing Docker image...$(RESET)"
	@if [ -z "$(DOCKER_USER)" ]; then \
		echo "$(YELLOW)Error: Please specify the 'DOCKER_USER' parameter, e.g., make docker-push DOCKER_USER=myuser tag=1.0.0$(RESET)"; \
		exit 1; \
	fi
	@if [ -z "$(tag)" ]; then \
		echo "$(YELLOW)Error: Please specify the 'tag' parameter, e.g., make docker-push DOCKER_USER=myuser tag=1.0.0$(RESET)"; \
		exit 1; \
	fi
	docker push $(DOCKER_USER)/$(SERVICE_NAME):$(tag)
	@echo "$(GREEN)Docker image pushed with tag '$(tag)'$(RESET)"
