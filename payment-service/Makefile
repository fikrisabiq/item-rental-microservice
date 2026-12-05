GREEN  := $(shell tput -Txterm setaf 2)
YELLOW := $(shell tput -Txterm setaf 3)
WHITE  := $(shell tput -Txterm setaf 7)
CYAN   := $(shell tput -Txterm setaf 6)
RESET  := $(shell tput -Txterm sgr0)

SERVICE_NAME ?= payment-service

## Live reload:
watch-prepare: ## Install the tools required for the watch command
	curl -sSfL https://raw.githubusercontent.com/air-verse/air/master/install.sh | sh

watch: ## Run the service with hot reload
	bin/air

## Build:
build: ## Build the service
	go build -o $(SERVICE_NAME)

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
	@if [ -z "$(tag)" ]; then \
		echo "$(YELLOW)Error: Please specify the 'tag' parameter, e.g., make docker-build tag=1.0.0$(RESET)"; \
		exit 1; \
	fi
	docker build --platform linux/amd64 -t $(DOCKER_USER)/$(SERVICE_NAME):$(tag) .
	@echo "$(GREEN)Docker image built with tag '$(tag)'$(RESET)"

docker-push: ## Push the Docker image with a specified tag
	@echo "$(CYAN)Pushing Docker image...$(RESET)"
	@if [ -z "$(tag)" ]; then \
		echo "$(YELLOW)Error: Please specify the 'tag' parameter, e.g., make docker-push tag=1.0.0$(RESET)"; \
		exit 1; \
	fi
	docker push $(DOCKER_USER)/$(SERVICE_NAME):$(tag)
	@echo "$(GREEN)Docker image pushed with tag '$(tag)'$(RESET)"
