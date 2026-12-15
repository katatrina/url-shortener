DATABASE_URL ?= postgres://root:secret@localhost:5432/url_shortener?sslmode=disable
MIGRATIONS_DIR = ./migrations

build:
	go build ./...

run:
	go run ./cmd/server

lint:
	golangci-lint run

migrate-create:
	goose -dir $(MIGRATIONS_DIR) -s create $(name) sql

migrate-up:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" up

migrate-reset:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" reset

migrate-down-1:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" down 1

migrate-status:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" status -v

seed:
	./scripts/seed.sh

COUNTRY_DB = dbip-country-lite.mmdb

# Usage: make country-db month=YYYY-MM
country-db:
	$(if $(month),,$(error month is required: make country-db month=YYYY-MM))
	curl -fsSL "https://download.db-ip.com/free/dbip-country-lite-$(month).mmdb.gz" -o $(COUNTRY_DB).gz
	gunzip -f $(COUNTRY_DB).gz

compose:
	docker compose up -d

compose-down:
	docker compose down