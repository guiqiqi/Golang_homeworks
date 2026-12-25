# Order Service — итоговый проект по Go

Backend-сервис заказов с PostgreSQL, транзакциями, версионированными миграциями, контекстом HTTP-запросов и корректной остановкой сервера. Контракт REST API из КР №1 сохранён.

## Возможности

- создание, получение и список заказов;
- валидация позиций и расчёт итоговой стоимости без переполнения;
- разрешённые переходы `new → processing → completed`, `new → cancelled`, `processing → cancelled`;
- история статусов в хронологическом порядке;
- единый JSON-формат ошибок и безопасное отображение внутренних ошибок;
- актуальный Swagger/OpenAPI и структурированные JSON-логи;
- пул соединений `pgxpool` и проверка PostgreSQL при старте и в `/health`;
- атомарное создание заказа и атомарная смена статуса с записью истории;
- передача `r.Context()` от HTTP-запроса до SQL;
- обработка `SIGINT`/`SIGTERM` и graceful shutdown с таймаутом;
- модульные, API и интеграционные тесты, включая откат транзакций;
- многоэтапный Dockerfile и Docker Compose.

## Требования

- Go 1.25 или новее;
- Docker с Compose v2 для запуска PostgreSQL и контейнерной версии;
- `curl` для проверки API;
- `jq` для автоматических проверок в `defense/demo.sh`;
- `make` для сокращённых команд, не обязателен.

Все команды выполняются из каталога `CW_1`. Если клонирован общий репозиторий домашних работ, сначала выполните:

```bash
git clone https://github.com/guiqiqi/Golang_homeworks.git
cd Golang_homeworks/CW_1
```

## Быстрый старт из чистого клона

```bash
cp .env.example .env
docker compose up -d postgres
docker compose exec postgres pg_isready -U order_service -d order_service
make migrate-up
set -a
source .env
set +a
make run
```

Проверка в другом терминале:

```bash
curl -i http://localhost:8080/health
```

Swagger UI: `http://localhost:8080/swagger/index.html`.

Переменные из `.env` загружаются в окружение командой `source .env`; само приложение этот файл не читает. В `.env.example` находятся только безопасные локальные значения.

## Запуск всего проекта в Docker

```bash
docker compose up -d --build
docker compose ps
curl -i http://localhost:8080/health
```

Сервис `migrate` применяет миграции, после чего запускается `app`. PostgreSQL использует постоянный том.

Остановка без удаления данных:

```bash
docker compose down
```

Полное удаление локальной базы, включая том:

```bash
docker compose down -v
```

Последняя команда удаляет все заказы и предназначена только для явного сброса демонстрационной базы.

## Конфигурация

| Переменная | Значение по умолчанию | Назначение |
|---|---|---|
| `HTTP_ADDR` | `:8080` | Адрес HTTP-сервера |
| `DATABASE_URL` | `postgres://order_service:order_service@localhost:5432/order_service?sslmode=disable` | Строка подключения PostgreSQL |
| `DB_MAX_CONNS` | `10` | Максимум соединений в пуле |
| `DB_MIN_CONNS` | `2` | Минимум соединений в пуле |
| `DB_MAX_CONN_LIFETIME` | `1h` | Максимальное время жизни соединения |
| `DB_MAX_CONN_IDLE_TIME` | `30m` | Время простоя до закрытия соединения |
| `DB_HEALTH_CHECK_PERIOD` | `30s` | Период проверки соединений пула |
| `DB_CONNECT_TIMEOUT` | `5s` | Таймаут подключения и первичного ping |
| `REQUEST_TIMEOUT` | `10s` | Общий таймаут HTTP-запроса |
| `SHUTDOWN_TIMEOUT` | `10s` | Время на завершение активных запросов |
| `TEST_DATABASE_URL` | локальная БД `order_service_test` | БД для интеграционных тестов |

Некорректные числа, длительности и соотношение `DB_MIN_CONNS > DB_MAX_CONNS` останавливают запуск с понятной ошибкой. Реальные пароли в Git добавлять нельзя.

## Миграции

Миграции находятся в `migrations/` и содержат отдельные up/down-файлы:

```text
000001_initial_schema.up.sql
000001_initial_schema.down.sql
```

```bash
make migrate-up
make migrate-version
make migrate-down
make migrate-test-up
make migrate-test-down
```

Команды используют `golang-migrate` версии `v4.18.3`. Можно выполнить тот же шаг без установки утилиты:

```bash
go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3 \
  -path migrations \
  -database "$DATABASE_URL" \
  up
```

Интеграционные тесты создают собственную схему и самостоятельно выполняют SQL up/down. Тестовая БД `order_service_test` создаётся скриптом `deploy/postgres/init/` при инициализации пустого PostgreSQL.

## Архитектура

```text
HTTP request + r.Context() + request_id + deadline
    → handler
    → service
    → repository + transaction
    → pgxpool
    → PostgreSQL
```

- `internal/handler` — маршруты, JSON, HTTP-коды, request ID, логирование и recovery;
- `internal/service` — валидация, расчёт стоимости, переходы статусов и история;
- `internal/order` — модель, предметные ошибки и интерфейс repository;
- `internal/repository/postgres` — SQL, транзакции и блокировка строки заказа;
- `internal/repository/memory` — тестовая реализация с атомарной транзакцией;
- `internal/database` — создание и первичная проверка пула `pgxpool`;
- `internal/config` — чтение и проверка переменных окружения;
- `cmd/api` — сборка зависимостей, запуск и graceful shutdown.

Для каждого запроса создаётся deadline из `REQUEST_TIMEOUT`. Handler передаёт его дальше через `request.Context()`. PostgreSQL-операции используют `ExecContext`, `QueryContext` и `QueryRowContext`, поэтому отмена запроса или истечение deadline прерывает SQL и откатывает транзакцию.

## Схема PostgreSQL

```text
orders
  id BIGSERIAL PK
  total_price BIGINT, CHECK >= 0
  status TEXT, CHECK допустимых значений
  created_at TIMESTAMPTZ
  ├── 1:N → order_items
  │          id BIGSERIAL PK
  │          order_id FK → orders.id ON DELETE CASCADE
  │          position, name, quantity > 0, price > 0
  │          UNIQUE(order_id, position)
  └── 1:N → order_status_history
             id BIGSERIAL PK
             order_id FK → orders.id ON DELETE CASCADE
             status, changed_at
```

Первичные ключи обеспечивают идентификацию, внешние ключи — ссылочную целостность, `CHECK` — предметные ограничения. `position` сохраняет порядок товаров из запроса.

Индекс `order_status_history_order_changed_idx (order_id, changed_at, id)` ускоряет запрос истории конкретного заказа с сортировкой по времени и ID. Уникальный индекс `order_items (order_id, position)` защищает порядок и помогает загрузке позиций заказа.

## Транзакции и остановка

Создание заказа, его позиций и первой записи истории выполняется в одной транзакции. При ошибке на любой вставке происходит полный откат.

Смена статуса также транзакционна: repository блокирует строку заказа через `SELECT ... FOR UPDATE`, service проверяет правило перехода, затем статус и история фиксируются вместе. Поэтому параллельные запросы не могут незаметно перезаписать друг друга.

При `SIGINT`/`SIGTERM` сервер:

1. перестаёт принимать новые соединения;
2. вызывает `http.Server.Shutdown` с `SHUTDOWN_TIMEOUT`;
3. ждёт завершения активных запросов;
4. при истечении таймаута принудительно закрывает оставшиеся соединения;
5. закрывает пул PostgreSQL и пишет JSON-лог `database pool closed`.

Для проверки достаточно нажать один `Ctrl+C` в терминале с приложением.

## REST API

| Метод | Путь | Назначение | Успех |
|---|---|---|---:|
| `GET` | `/health` | Доступность сервиса и PostgreSQL | `200` |
| `POST` | `/api/v1/orders` | Создание заказа | `201` |
| `GET` | `/api/v1/orders` | Список заказов | `200` |
| `GET` | `/api/v1/orders/{id}` | Заказ по ID | `200` |
| `PATCH` | `/api/v1/orders/{id}/status` | Смена статуса | `200` |
| `GET` | `/api/v1/orders/{id}/history` | История статусов | `200` |

Создание заказа:

```bash
curl -i -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":150000}]}'
```

Изменение статуса:

```bash
curl -i -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' \
  -d '{"status":"processing"}'
```

Успешный ответ заказа:

```json
{
  "id": 1,
  "items": [
    {
      "name": "Keyboard",
      "quantity": 2,
      "price": 150000
    }
  ],
  "total_price": 300000,
  "status": "new",
  "created_at": "2026-12-26T10:00:00Z"
}
```

История `new → processing → completed` возвращается массивом в том же порядке. `History` не добавляется в обычный JSON заказа, как и в КР №1.

## Ошибки

```json
{
  "error": "status transition is not allowed",
  "code": "INVALID_STATUS_TRANSITION"
}
```

| HTTP-код | Код ошибки | Ситуация |
|---:|---|---|
| `400` | `INVALID_JSON` | Некорректный JSON или неизвестное поле |
| `400` | `INVALID_ORDER` | Невалидные позиции или переполнение стоимости |
| `400` | `INVALID_STATUS` | Неизвестный целевой статус |
| `400` | `INVALID_REQUEST` | Некорректный ID |
| `404` | `ORDER_NOT_FOUND` | Заказ не найден |
| `408` | `REQUEST_CANCELLED` | Запрос отменён до завершения |
| `409` | `INVALID_STATUS_TRANSITION` | Запрещённый переход статуса |
| `500` | `INTERNAL_ERROR` | Неожиданная внутренняя ошибка |
| `503` | `DATABASE_UNAVAILABLE` | PostgreSQL недоступен |
| `504` | `REQUEST_TIMEOUT` | Истёк deadline запроса |

Внутренние детали SQL-ошибок не возвращаются клиенту. Каждый запрос получает `X-Request-ID`, а JSON-лог содержит method, path, status, duration и request_id.

## Swagger

После запуска доступны:

- UI: `http://localhost:8080/swagger/index.html`;
- JSON: `http://localhost:8080/swagger/doc.json`;
- исходники: `docs/docs.go`, `docs/swagger.json`, `docs/swagger.yaml`.

Перегенерация:

```bash
make swagger
```

Используется зафиксированная версия `swag v1.16.6`.

## Тесты

Модульные и API-тесты без внешней БД:

```bash
make test
go test -race ./...
```

Интеграционные тесты выполняются на реальном PostgreSQL:

```bash
docker compose up -d postgres
make test-integration
make test-integration-race
```

Без `make`:

```bash
go test -tags=integration ./internal/repository/postgres -count=1 -v
go test -race -tags=integration ./internal/repository/postgres -count=1 -v
```

Для последних двух команд переменная `TEST_DATABASE_URL` должна указывать на существующую БД. Значение по умолчанию уже настроено в Makefile.

Полная локальная проверка:

```bash
make fmt
make vet
make test-all
go build ./...
```

Интеграционные тесты проверяют up/down на пустой схеме, сохранение заказа с позициями и историей, откат при ошибке вставки позиции, откат при ошибке вставки истории и отменённый context. Каждый тест использует отдельную PostgreSQL-схему.

## Проверка сохранения данных после перезапуска

```bash
curl http://localhost:8080/api/v1/orders/1
curl http://localhost:8080/api/v1/orders/1/history
```

Остановите приложение одним `Ctrl+C`, запустите его снова с той же `DATABASE_URL` и повторите запросы. ID, позиции, статус и история сохранятся.

## Материалы к защите

- `DEFENSE.md` — полный план подготовки на русском и китайском;
- `defense/presentation.html` — четырёхслайдовая презентация на русском;
- `defense/demo.sh` — проверяемый сценарий API для живого демо;
- `defense/package-code.sh` — создание локального архива `defense/all-code.zip` со всеми исходниками и материалами.

Реализованное расширение: Docker Compose. JWT, каталог, корзина и gRPC не реализованы и не требуются для базовой версии.
