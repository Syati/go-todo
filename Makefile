.PHONY: dev run test lint check build up down migrate rollback db-status seed generate generate-sql generate-views generate-assets format-views tools bootstrap credentials-edit credentials-run credentials-rotate
dev: generate-views generate-assets
	mise exec -- air
run: generate-views generate-assets
	mise exec -- go run ./cmd/go-todo serve
test: generate-views generate-assets
	mise exec -- go test -race ./...
lint: generate-views generate-assets
	mise exec -- golangci-lint run --fix
check:
	mise exec -- go tool templ generate -check
	mise exec -- go vet ./...
build: generate-views generate-assets
	mise exec -- go build -o bin/go-todo ./cmd/go-todo
up:
	docker compose up -d --wait db
down:
	docker compose down
migrate:
	mise exec -- go run ./cmd/go-todo db up
rollback:
	mise exec -- go run ./cmd/go-todo db down
db-status:
	mise exec -- go run ./cmd/go-todo db status
seed:
	mise exec -- go run ./cmd/go-todo db seed
generate: generate-sql generate-views generate-assets
generate-sql:
	mise exec -- sqlc generate
generate-views:
	mise exec -- go tool templ generate
generate-assets:
	npm run build --prefix assets
format-views:
	mise exec -- go tool templ fmt internal/views
	mise exec -- go tool templ generate
tools:
	mise exec -- go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
bootstrap:
	mise exec -- go run ./cmd/go-todo admin bootstrap

# 本番の認証情報（SOPS + age）。使い方は docs/credentials.md を参照。
CREDENTIALS_FILE ?= config/credentials/production.enc.yaml
ARGS ?= serve
export SOPS_AGE_KEY_FILE ?= $(HOME)/.config/sops/age/keys.txt
credentials-edit:
	@mkdir -p $(dir $(CREDENTIALS_FILE))
	mise exec -- sops edit $(CREDENTIALS_FILE)
credentials-run: build
	mise exec -- sops exec-env --same-process $(CREDENTIALS_FILE) './bin/go-todo --env production $(ARGS)'
credentials-rotate:
	mise exec -- sops updatekeys --yes $(CREDENTIALS_FILE)
	mise exec -- sops rotate --in-place $(CREDENTIALS_FILE)
