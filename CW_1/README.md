# Order Service

Первый рабочий прототип backend-сервиса заказов на Go. Сервис принимает и валидирует заказы, рассчитывает стоимость, управляет допустимыми переходами статусов и хранит историю изменений.

На текущем этапе данные хранятся в памяти процесса и сбрасываются при перезапуске приложения.

## Возможности

- создание заказа из одной или нескольких позиций;
- автоматический расчёт итоговой стоимости;
- получение одного заказа и списка заказов;
- изменение статуса по заданным бизнес-правилам;
- получение истории статусов;
- валидация JSON и предметных данных;
- единый JSON-формат ошибок;
- структурированные логи `log/slog`;
- middleware логирования и восстановления после паники;
- Swagger UI и сгенерированная спецификация;
- table-driven модульные тесты бизнес-логики.

## Архитектура

```text
HTTP request → handler → service → repository interface → in-memory repository
```

- `internal/handler` разбирает HTTP-запросы, формирует JSON-ответы и отображает ошибки в HTTP-коды;
- `internal/service` содержит бизнес-правила и зависит только от интерфейса репозитория;
- `internal/repository/memory` реализует потокобезопасное хранилище в памяти;
- `internal/order` содержит предметную модель, ошибки и интерфейс хранилища;
- `cmd/api` собирает зависимости через конструкторы и запускает HTTP-сервер.

## Модель и правила

Позиция заказа:

```json
{
  "name": "Keyboard",
  "quantity": 1,
  "price": 500000
}
```

- название позиции не может быть пустым;
- `quantity` должен быть больше нуля;
- `price` должен быть больше нуля и хранится в минимальных денежных единицах;
- `total_price` равен сумме `price × quantity`;
- новый заказ всегда получает статус `new` и начальную запись истории.

Допустимые переходы:

```text
new → processing → completed
new → cancelled
processing → cancelled
```

Статусы `completed` и `cancelled` являются конечными.

## API

| Метод | Путь | Назначение | Успех |
|---|---|---|---:|
| `GET` | `/health` | Проверка доступности | `200` |
| `POST` | `/api/v1/orders` | Создание заказа | `201` |
| `GET` | `/api/v1/orders` | Список заказов | `200` |
| `GET` | `/api/v1/orders/{id}` | Получение заказа | `200` |
| `PATCH` | `/api/v1/orders/{id}/status` | Изменение статуса | `200` |
| `GET` | `/api/v1/orders/{id}/history` | История статусов | `200` |

Создание заказа:

```bash
curl -i http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{
    "items": [
      {"name": "Keyboard", "quantity": 1, "price": 500000}
    ]
  }'
```

Изменение статуса:

```bash
curl -i -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' \
  -d '{"status": "processing"}'
```

Успешный ответ заказа:

```json
{
  "id": 1,
  "items": [
    {
      "name": "Keyboard",
      "quantity": 1,
      "price": 500000
    }
  ],
  "total_price": 500000,
  "status": "new",
  "created_at": "2026-12-07T12:00:00Z"
}
```

История возвращается отдельным эндпоинтом в хронологическом порядке:

```json
[
  {
    "status": "new",
    "changed_at": "2026-12-07T12:00:00Z"
  }
]
```

## Ошибки

Все ошибки используют один формат:

```json
{
  "error": "status transition is not allowed",
  "code": "INVALID_STATUS_TRANSITION"
}
```

| HTTP-код | Код ошибки | Ситуация |
|---:|---|---|
| `400` | `INVALID_JSON` | Некорректный JSON, неизвестное поле или несколько JSON-объектов |
| `400` | `INVALID_ORDER` | Невалидные позиции или переполнение стоимости |
| `400` | `INVALID_STATUS` | Неизвестный целевой статус |
| `400` | `INVALID_REQUEST` | Некорректный идентификатор |
| `404` | `ORDER_NOT_FOUND` | Заказ не найден |
| `409` | `INVALID_STATUS_TRANSITION` | Переход статуса запрещён |
| `500` | `INTERNAL_ERROR` | Неожиданная внутренняя ошибка |

Внутренние подробности ошибок не возвращаются клиенту. Сервис использует `errors.Is`, а HTTP-слой — `errors.As` для вывода безопасного сообщения `ValidationError`.

## Логирование

Каждый запрос логируется в JSON и содержит:

- `method`;
- `path`;
- `status`;
- `duration`;
- `request_id`.

`X-Request-ID` возвращается в заголовках ответа. Recovery middleware записывает информацию о панике и возвращает безопасный ответ `500`, не завершая работу сервера.

## Swagger

После запуска приложения:

- UI: [http://localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html);
- JSON: [http://localhost:8080/swagger/doc.json](http://localhost:8080/swagger/doc.json);
- исходные артефакты: `docs/docs.go`, `docs/swagger.json`, `docs/swagger.yaml`.

Для регенерации документации:

```bash
make swagger
```

Команда использует зафиксированную версию `swag`, поэтому отдельная глобальная установка не требуется.

## Запуск

Требуется Go 1.22 или новее.

```bash
go mod download
go run ./cmd/api
```

По умолчанию сервер слушает `:8080`. Адрес можно изменить переменной `HTTP_ADDR`:

```bash
HTTP_ADDR=127.0.0.1:9090 go run ./cmd/api
```

Проверка:

```bash
curl http://localhost:8080/health
```

## Проверка

```bash
go test ./...
go test ./internal/service/... -cover
go vet ./...
go build ./...
```

Модульные тесты используют `testify/require`, описывают успешные и ошибочные сценарии table-driven и подменяют репозиторий через интерфейс. Покрытие пакета `internal/service` составляет 100%.

## Структура проекта

```text
cmd/api/main.go
docs/
internal/handler/
internal/order/
internal/repository/memory/
internal/service/
```

## Ограничения текущего этапа

- хранилище находится в памяти;
- аутентификация и авторизация не реализованы;
- PostgreSQL, миграции, Docker и интеграционные тесты вынесены в следующие этапы проекта.
