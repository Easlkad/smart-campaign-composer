.PHONY: up down test

up:
	docker compose up --build

down:
	docker compose down

# Runs both test suites, even when the first one fails.
test:
	docker compose run --rm --build web-test; \
	web=$$?; \
	docker compose run --rm --build backend-test; \
	backend=$$?; \
	docker compose rm --stop --force --volumes postgres-test redis-test; \
	test $$web -eq 0 && test $$backend -eq 0
