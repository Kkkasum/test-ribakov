# Ribakov Test

## Getting Started

```bash
docker compose up -d

curl http://localhost:8080/health # check health
```

Сервис будет доступен на `http://localhost:8080`.

## Envs

```env
DATABASE_URL=
PORT=
AUTH_TOKEN=
```

## Тесты

Тесты интеграционные — требуют живую БД.

```bash
docker compose up postgres -d

TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5434/withdrawals?sslmode=disable" \
  go test ./tests/... -v -count=1
```

## P.S.

Пользовательский баланс имеет тип `int64` (`BIGINT`).

Также для простоты кода использовал std-пакет `database/sql` вместо привычных мне query-билдеров.

Консистентность баланса пользователя на уровне базы обеспечивается блокировкой строки с помощью конструкции `FOR UPDATE`.
