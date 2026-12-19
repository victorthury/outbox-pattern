# AGENTS.md

Comandos para inicializar o `users-api`. Rode tudo a partir de `services/users-api`, exceto o Docker, que roda na raiz do repo.

## 1. Pré-requisitos

- Node.js 20.19+ ou 22.12+ e pnpm.
- Docker, para o PostgreSQL (e RabbitMQ).

## 2. Instalar dependências

```bash
pnpm install
```

## 3. Variáveis de ambiente

```bash
cp .env.example .env
```

`DATABASE_URL` (padrão `postgres://outbox:outbox@localhost:5432/outbox`) e `PORT` (padrão `3000`). O `.env` não é versionado. Os scripts `start*` carregam o arquivo com `--env-file .env`.

## 4. Subir a infraestrutura (na raiz do repo)

```bash
docker compose up -d postgres rabbitmq
```

## 5. Migrations (Drizzle)

```bash
pnpm db:generate   # gera SQL a partir de src/db/schema.ts (pasta ./drizzle)
pnpm db:migrate    # aplica as migrations no banco
```

## 6. Rodar a API

```bash
pnpm start:dev     # watch mode
pnpm start         # sem watch
pnpm build && pnpm start:prod   # produção (exige DATABASE_URL no ambiente)
```

A API escuta em `http://localhost:3000`.

## 7. Swagger

Disponível fora de produção (`NODE_ENV !== 'production'`):

- UI: `http://localhost:3000/docs`
- JSON: `http://localhost:3000/docs-json`

## 8. Qualidade

```bash
pnpm lint
pnpm test               # unitários: src/**/*.spec.ts
pnpm test:integration   # integração: test/**/*.int-spec.ts (precisa do Postgres no ar)
```

## Rodando tudo via Docker

Na raiz do repo: `docker compose --profile apps up -d --build`.
