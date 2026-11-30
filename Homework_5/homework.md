
# HTTP-server 

поднять http сервер по конфигурируему порту; поддержать обработку:
- GET /healthz — возвращает http статус 200 и строчку ok
- POST /users — принимает json вида {"name": "Alice", "age": 30 }, валидировать заполнение полей и возвращать 200 с телом {id: "generated uuid.v7"} или 400 с описанием ошибки
- GET /users — возвращает список c полями id, name, age
- GET /users/:user_id — возвращает пользователя по ключу или 404
- PUT /users/:user_id — принимает json вида {"name": "Alice", "age": 30 } и редактирует пользователя по ключу
- DELETE /users/:user_id — удаляет пользователя по ключу
- хранить данные в памяти
- добавить middleware, обрабатывающий панику
- добавить middleware, добавляющую request_id в logger
- логировать каждый запрос: метод, путь, статус и продолжительность в миллисекундах
- ОПЦИОНАЛЬНО вынести логику работу с пользователями в отдельный компонент через интерфейс и написать тесты на http обработчики 
```
type UserService interface {
    Get(context.Context) ([]domain.User, error)
    GetById(context.Context, string) (domain.User, error)
    Create(context.Context, string, domain.CreateUser) (domain.User, error)
    Update(context.Context, string, domain.User) error
    Delete(context.Context, string) error
}
```