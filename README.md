# Stepan bot

Небольшой production-shaped Telegram-бот для общего списка подготовки к отпуску. Проект намеренно разделён на слои, чтобы показать типичную структуру Go-сервиса:

```text
cmd/stepan/                 composition root и lifecycle процесса
internal/config/            конфигурация из окружения
internal/domain/            бизнес-сущности
internal/classifier/        локальная классификация записей
internal/service/           use cases и валидация
internal/storage/postgres/  repository и встроенные миграции
internal/telegram/          Telegram transport, parsing и rendering
```

Зависимости направлены внутрь: Telegram и PostgreSQL зависят от service/domain, но бизнес-логика не знает о Telegram API или SQL.

## Возможности

- `@stepan_bot Сок` или `/add Сок` — добавить запись с автоматической категорией.
- `/add Документы | Загранпаспорт` — добавить в указанную категорию.
- `/list` — показать сгруппированный список.
- `/edit <id> <текст>`, `/move <id> <категория>`, `/delete <id>` — изменить список.
- `/edit`, `/move` и `/delete` без параметров — выбрать запись кнопкой.
- `/pinlist` — создать закреплённое сообщение и обновлять его после каждого изменения.
- `/unpinlist` — открепить список и отключить автообновление.
- `/help` — показать справку.

Все операции изолированы по Telegram `chat_id`. Любой участник группы может менять общий список.

## Создание бота

1. Откройте [@BotFather](https://t.me/BotFather), выполните `/newbot` и сохраните токен.
2. Добавьте созданного бота в групповой чат.
3. Для `/pinlist` назначьте бота администратором с правом закреплять сообщения. Остальные команды административных прав не требуют.
4. Privacy Mode можно оставить включённым: бот реагирует только на команды и явное `@упоминание`.
5. При желании задайте команды через `/setcommands` в BotFather:

```text
add - добавить запись
list - показать список
edit - изменить запись
move - сменить категорию
delete - удалить запись
pinlist - закрепить автообновляемый список
unpinlist - отключить закреплённый список
help - справка
```

## Запуск в Docker Compose

```bash
cp .env.example .env
# заполните BOT_TOKEN и POSTGRES_PASSWORD
docker compose up --build -d
docker compose logs -f bot
```

PostgreSQL хранит данные и ID закреплённого сообщения в named volume `postgres-data`. Пароль передаётся боту отдельной переменной `PGPASSWORD`, поэтому специальные символы не ломают строку подключения. При старте бот с ограниченным backoff ждёт базу, проверяет checksums уже применённых миграций и применяет новые миграции в транзакции под advisory lock. Если закреплённое сообщение удалили вручную, бот создаст замену при следующем изменении списка. Временная ошибка Telegram не приводит к созданию дубликата и не откатывает изменение записи.

Контейнер приложения запускается без root, с read-only filesystem, без Linux capabilities и с ограниченной ротацией логов. В образ встроен healthcheck:

- `/livez` сообщает, что процесс принимает HTTP-запросы;
- `/readyz` дополнительно проверяет соединение с PostgreSQL.

Порт `8080` доступен только внутри Compose-сети и не публикуется на хост.

Остановить сервисы:

```bash
docker compose down
```

Команда не удаляет данные. Удаление volume через `docker compose down -v` необратимо.

## Локальная разработка

Нужны Go 1.26+ и PostgreSQL. Можно запустить только базу из Compose, опубликовав для неё порт локально, либо использовать свою PostgreSQL. Обязательные переменные:

```bash
export BOT_TOKEN='...'
export DATABASE_URL='postgres://stepan:password@localhost:5432/stepan?sslmode=disable'
go run ./cmd/stepan
```

Вместо `DATABASE_URL` можно использовать стандартные переменные libpq: обязательные `PGHOST`, `PGDATABASE`, `PGUSER` и, при необходимости, `PGPORT`, `PGPASSWORD`, `PGSSLMODE`. Это именно тот вариант, который использует Compose.

`.env` загружается опционально и не попадает в Git. Дополнительные настройки: `LOG_LEVEL`, `LOG_FORMAT`, `TELEGRAM_WORKERS`, `DATABASE_MAX_CONNS`, `DATABASE_MIN_CONNS`, `QUERY_TIMEOUT`, `STARTUP_TIMEOUT`, `SHUTDOWN_TIMEOUT`, `MAX_ITEM_LENGTH`, `HEALTH_ADDR`. Некорректные числа и duration-значения считаются ошибкой конфигурации и останавливают запуск; duration задаются в формате Go, например `500ms`, `5s`, `1m`.

Проверки:

```bash
go test ./...
go vet ./...
# или все основные проверки одной командой
make check
```

Integration-тест repository автоматически пропускается без `TEST_DATABASE_URL`. Используйте отдельную тестовую базу: тест очищает таблицу `items`.

```bash
TEST_DATABASE_URL='postgres://...' go test ./internal/storage/postgres -run Integration -v
```

## Логи и эксплуатация

По умолчанию `slog` пишет JSON в stdout. Логи содержат operation, `chat_id`, `user_id`, `update_id`, item ID, duration и метаданные сборки, но не токен, URL базы или полный текст записей. Docker ограничивает каждый log-файл 10 MB и хранит три файла. На каждый push и pull request GitHub Actions проверяет форматирование, `go mod tidy`, race-тесты, `go vet`, сборку бинарника и Docker-образа. Dependabot еженедельно проверяет Go-модули (включая `vendor`) и GitHub Actions.

Пример резервной копии:

```bash
docker compose exec -T postgres pg_dump -U stepan -d stepan -Fc > stepan.dump
```

Восстановление следует выполнять в пустую базу командой `pg_restore` после остановки контейнера бота.
