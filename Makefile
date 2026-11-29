# Переменные из .env (если есть) попадают в окружение команд.
ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: help db-up db-down backend webapp test test-integration sqlc lint build specs

help: ## Список команд
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

db-up: ## Поднять Postgres в Docker
	docker compose up -d --wait postgres

db-down: ## Остановить Postgres
	docker compose down

backend: ## Запустить API + бота + планировщик (миграции применяются при старте)
	cd backend && go run ./cmd/migryonok

webapp: ## Запустить Mini App в режиме разработки (http://localhost:5173)
	cd webapp && npm run dev

test: ## Unit-тесты backend + сборка webapp
	cd backend && go vet ./... && go test ./...
	cd webapp && npm run lint && npm run build

test-integration: ## Тесты backend с реальной БД (нужен make db-up)
	cd backend && TEST_DATABASE_URL="$(DATABASE_URL)" go test ./...

sqlc: ## Перегенерировать код запросов из backend/internal/storage/queries
	cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

specs: ## Проверить спеки OpenSpec
	npx -y @fission-ai/openspec@2.2.0 validate --all --strict

build: ## Собрать бинарник и статику
	cd backend && go build -o bin/migryonok ./cmd/migryonok
	cd webapp && npm run build
