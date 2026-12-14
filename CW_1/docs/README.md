# Swagger

Здесь находятся сгенерированные артефакты Swagger:

- `docs.go` — регистрация спецификации во время запуска;
- `swagger.json` — JSON-спецификация API;
- `swagger.yaml` — YAML-спецификация API.

Swagger UI доступен по `/swagger/index.html`, а спецификация — по `/swagger/doc.json`.

Для регенерации выполните из корня репозитория:

```bash
make swagger
```

Команда запускает `swag init -g cmd/api/main.go -o docs --parseDependency --parseInternal` через зафиксированную версию `swag` из `go.mod`.
