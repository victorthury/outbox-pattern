# relay

Lê os eventos `PENDING` da tabela `outbox_users` e os publica no RabbitMQ, em paralelo.

## Como funciona

1. Abre uma transação e reivindica um lote com `SELECT ... FOR UPDATE SKIP LOCKED` (mais antigos primeiro). Várias instâncias do relay podem rodar juntas sem pegar os mesmos eventos.
2. Distribui o lote entre `RELAY_WORKERS` workers (goroutines), cada um com seu canal AMQP. Os eventos do mesmo usuário vão sempre para o mesmo worker, então ficam em ordem. Usuários diferentes são publicados em paralelo.
3. Cada publicação espera o *publisher confirm* do broker (`mandatory`, então mensagem sem fila é erro, não perda silenciosa).
4. Os eventos confirmados viram `PUBLISHED` na mesma transação. Os que falharam continuam `PENDING` e são tentados no próximo ciclo.

A entrega é **at-least-once**: o consumidor deve deduplicar pelo `message_id`, que é o id do evento no outbox.

## Mensagem

- Exchange `users.events` (topic, durável) e fila `users.events` ligada a `user.*`.
- Routing key: `NEW_USER_REGISTERED` → `user.registered`, `USER_UPDATED` → `user.updated`.
- Corpo: o `payload` do outbox (JSON). Headers: `user_id`. Propriedades: `message_id`, `type`, `timestamp`.

## Configuração (variáveis de ambiente)

| Variável | Padrão | |
|---|---|---|
| `DATABASE_URL` | — | obrigatória |
| `RABBITMQ_URL` | — | obrigatória |
| `RABBITMQ_EXCHANGE` | `users.events` | |
| `RABBITMQ_QUEUE` | `users.events` | |
| `RELAY_WORKERS` | `4` | publicadores em paralelo |
| `RELAY_BATCH_SIZE` | `100` | eventos por lote |
| `RELAY_POLL_INTERVAL` | `1s` | espera quando não há eventos |

## Rodar

```bash
# na raiz do repo
docker compose up -d postgres rabbitmq

cd services/relay
export DATABASE_URL=postgres://outbox:outbox@localhost:5432/outbox
export RABBITMQ_URL=amqp://outbox:outbox@localhost:5672/
go run ./cmd/relay

go test -race ./...
```

Pela imagem: `docker compose --profile apps up -d --build relay`.
