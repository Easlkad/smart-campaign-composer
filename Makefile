.PHONY: up down test

up:
	docker compose up --build

down:
	docker compose down

test:
	docker compose run --rm --build backend-test
