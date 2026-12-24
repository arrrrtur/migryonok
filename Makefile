# Переменные из .env (если есть) попадают в окружение команд.
ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: help db-up db-down backend webapp test e2e test-integration sqlc lint lint-fix build specs api-types

GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

help: ## Список команд
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

db-up: ## Поднять Postgres в Docker
	docker compose up -d --wait postgres

db-down: ## Остановить Postgres
	docker compose down

backend: ## Запустить API + бота + планировщик (миграции применяются при старте)
	cd backend && go run ./cmd/migryonok

webapp: ## Запустить Mini App в режиме разработки (http://localhost:5173)
	cd webapp && npm run dev

lint: ## Линтеры: golangci-lint (backend, конфиг backend/.golangci.yml) + oxlint (webapp)
	cd backend && go vet ./... && $(GOLANGCI_LINT) run
	cd webapp && npm run lint

lint-fix: ## Автоисправления линтеров и форматирование
	cd backend && $(GOLANGCI_LINT) run --fix
	cd webapp && npm run lint -- --fix

test: lint ## Линтеры + unit-тесты backend и webapp + сборка webapp
	cd backend && go test ./...
	cd webapp && npm test && npm run build

e2e: ## Скриншоты экранов Mini App (Playwright, нужен npx playwright install chromium)
	cd webapp && npm run e2e

test-integration: ## Тесты backend с реальной БД (нужен make db-up)
	cd backend && TEST_DATABASE_URL="$(DATABASE_URL)" go test -p 1 ./... # пакеты с БД по очереди, как в CI

sqlc: ## Перегенерировать код запросов из backend/internal/storage/queries
	cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

api-types: ## Обновить webapp/src/api/schema.gen.ts из структур API
	cd backend && UPDATE_API_TYPES=1 go test -count=1 -run TestAPISchema ./internal/httpapi

specs: ## Проверить спеки OpenSpec
	npx -y @fission-ai/openspec@2.2.0 validate --all --strict

build: ## Собрать бинарник и статику
	cd backend && go build -o bin/migryonok ./cmd/migryonok
	cd webapp && npm run build
