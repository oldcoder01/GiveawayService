.PHONY: up down logs test tidy

up:
	docker compose up --build

down:
	docker compose down -v

logs:
	docker compose logs -f --tail=200

tidy:
	go mod tidy

test:
	go test ./...
