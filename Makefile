.PHONY: dev up down migrate seed test e2e build clean

dev:
	@test -f .env || cp .env.example .env
	docker compose up -d --wait postgres
	pnpm install --frozen-lockfile
	go -C backend build -o bin/andiamo-api ./cmd/api
	@cd backend && (./bin/andiamo-api & pid=$$!; trap 'kill "$$pid" 2>/dev/null || true' EXIT; cd ..; pnpm --parallel --filter "./web-*" dev --host 127.0.0.1)

up:
	docker-compose up -d

down:
	docker-compose down

test:
	cd backend && go test -v ./...

e2e:
	node scripts/verify_e2e.mjs
	node scripts/release.mjs
	node scripts/journeys.mjs

build:
	cd backend && go build -o bin/andiamo-api ./cmd/api
	pnpm -r build

clean:
	rm -rf backend/bin backend/uploads/*
	pnpm -r exec rm -rf dist node_modules
