# consumer

Consome a fila `users.events` do RabbitMQ e imprime cada mensagem (log JSON), **uma vez por mensagem**.

## Idempotência

A entrega do relay é at-least-once, então a mesma mensagem pode chegar mais de uma vez. A chave de idempotência é o `message_id` (o id do evento no outbox).

- Tabela `processed_messages` (migration no `users-api`), chave primária `(consumer, message_id)`.
- Para cada mensagem, numa única transação: `INSERT ... ON CONFLICT DO NOTHING`; se inseriu, executa o handler; commit; só então `ack`.
- Cópia repetida: o insert não grava nada, o handler é pulado (log `duplicate message skipped`) e a mensagem é confirmada.
- Handler com erro: rollback, a chave não é gravada, a mensagem volta à fila e é tentada de novo.
- Cópias simultâneas da mesma mensagem são serializadas pelo lock da linha.
- Mensagem sem `message_id` é descartada (não dá para deduplicar).
- Limite: um efeito fora do banco (como o print) não participa da transação. Se o processo cair entre o efeito e o commit, a mensagem é refeita. Para efeitos externos, o destino também precisa ser idempotente.

## Configuração

| Variável | Padrão | |
|---|---|---|
| `DATABASE_URL` | — | obrigatória |
| `RABBITMQ_URL` | — | obrigatória |
| `RABBITMQ_QUEUE` | `users.events` | |
| `CONSUMER_NAME` | `users-events-printer` | escopo das chaves: consumers diferentes não compartilham chaves |
| `CONSUMER_PREFETCH` | `10` | |

## Rodar

```bash
export DATABASE_URL=postgres://outbox:outbox@localhost:5432/outbox
export RABBITMQ_URL=amqp://outbox:outbox@localhost:5672/
go run ./cmd/consumer

go test -race ./...   # os testes de idempotência usam o Postgres/RabbitMQ acima
```

Pela imagem: `docker compose --profile apps up -d --build consumer`. Antes, aplique as migrations: `pnpm db:migrate` em `services/users-api`.
