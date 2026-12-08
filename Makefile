include .env
export

.PHONY: up down logs ps web api bot migrate migrate-down migrate-status dbshell

COMPOSE_FILE=infra/docker-compose.yml

up:
	docker compose -f $(COMPOSE_FILE) up -d --build --remove-orphans

down:
	docker compose -f $(COMPOSE_FILE) down

logs:
	docker compose -f $(COMPOSE_FILE) logs -f

ps:
	docker compose -f $(COMPOSE_FILE) ps

web:
	docker compose -f $(COMPOSE_FILE) up -d --build --no-deps web

api:
	docker compose -f $(COMPOSE_FILE) up -d --build --no-deps api

bot:
	docker compose -f $(COMPOSE_FILE) up -d --build --no-deps bot

migrate:
	docker compose -f $(COMPOSE_FILE) run --rm migrate up

migrate-down:
	docker compose -f $(COMPOSE_FILE) run --rm migrate down1

migrate-status:
	docker compose -f $(COMPOSE_FILE) run --rm migrate status

dbshell:
	docker compose -f $(COMPOSE_FILE) exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)
