.PHONY: dev up down migrate seed test e2e build clean

dev:
	docker-compose up -d postgres
	pnpm install
	cd backend && go run ./cmd/api &
	pnpm --parallel --filter "./web-*" dev

up:
	docker-compose up -d

down:
	docker-compose down

test:
	cd backend && go test -v ./...

e2e:
	pnpm --filter web-customer test:e2e

build:
	cd backend && go build -o bin/andiamo-api ./cmd/api
	pnpm -r build

clean:
	rm -rf backend/bin backend/uploads/*
	pnpm -r exec rm -rf dist node_modules
