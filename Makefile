tests := test-web test-backend test-alerts
checks := check-static check-go-vulnerabilities check-npm-vulnerabilities check-secrets

.PHONY: up down test check eval $(tests) $(checks)

up:
	docker compose up --build

down:
	docker compose down

# Runs all of them at the same time, even when one fails.
test:
	$(MAKE) --jobs --keep-going $(tests)

check:
	$(MAKE) --jobs --keep-going $(checks)

test-web:
	docker compose run --rm --build web-test

test-backend:
	docker compose run --rm --build backend-test; \
	result=$$?; \
	docker compose rm --stop --force --volumes postgres-test redis-test; \
	exit $$result

test-alerts:
	docker compose run --rm alerts-test

check-static:
	docker compose run --rm --build static-check

check-go-vulnerabilities:
	docker compose run --rm --build go-vulnerabilities-check

check-npm-vulnerabilities:
	docker compose run --rm npm-vulnerabilities-check

check-secrets:
	docker compose run --rm secrets-check

# Uses the real Claude API when ANTHROPIC_API_KEY is set in .env.
eval:
	docker compose run --rm --build -T eval; \
	result=$$?; \
	docker compose rm --stop --force --volumes postgres-eval; \
	exit $$result
