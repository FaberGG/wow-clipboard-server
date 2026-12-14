COMPOSE := docker compose -f deploy/docker-compose.yml
# Evita que Git Bash en Windows convierta rutas como /migrations en C:/Program Files/Git/...
export MSYS_NO_PATHCONV := 1
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: help run build test lint sqlc db-up db-down migrate migrate-down up down

help: ## Lista los comandos
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

run: ## Ejecuta el servidor en local (requiere .env y la BD levantada)
	go run ./cmd/server

build: ## Compila el binario en bin/server
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/server ./cmd/server

test: ## Ejecuta los tests con detector de carreras
	go test -race ./...

lint: ## Análisis estático
	go vet ./...

sqlc: ## Regenera internal/store/db a partir de db/queries
	sqlc generate
	go mod tidy

db-up: ## Levanta PostgreSQL y aplica migraciones
	$(COMPOSE) up -d postgres migrate

db-down: ## Para PostgreSQL (conserva los datos)
	$(COMPOSE) stop postgres

migrate: ## Aplica migraciones pendientes
	$(COMPOSE) run --rm migrate

migrate-down: ## Revierte la última migración
	$(COMPOSE) run --rm migrate -path=/migrations -database=postgres://wow:wow-dev-only@postgres:5432/wow_clipboard?sslmode=disable down 1

up: ## Levanta todo (BD, migraciones y servidor en Docker)
	$(COMPOSE) up -d --build

down: ## Para y elimina los contenedores (conserva volúmenes)
	$(COMPOSE) down
