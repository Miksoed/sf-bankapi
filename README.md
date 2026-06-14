# Bank Service REST API

REST API банковского сервиса на Go: регистрация и аутентификация пользователей,
банковские счета, виртуальные карты, переводы, кредиты с аннуитетными платежами,
аналитика, интеграция с ЦБ РФ (SOAP) и SMTP-уведомления.

## Стек технологий

- **Язык:** Go 1.23+
- **Маршрутизация:** [gorilla/mux](https://github.com/gorilla/mux)
- **БД:** PostgreSQL 17 + расширение `pgcrypto`, драйвер [lib/pq](https://github.com/lib/pq)
- **Аутентификация:** JWT ([golang-jwt/jwt/v5](https://github.com/golang-jwt/jwt))
- **Логирование:** [logrus](https://github.com/sirupsen/logrus)
- **Шифрование:** bcrypt (пароли, CVV), HMAC-SHA256 (целостность данных карт),
  PGP-симметричное шифрование ([ProtonMail/go-crypto](https://github.com/ProtonMail/go-crypto)) для номера и срока карты
- **Email:** [gomail.v2](https://github.com/go-gomail/gomail)
- **XML/SOAP:** [beevik/etree](https://github.com/beevik/etree) для интеграции с ЦБ РФ

## Архитектура

Приложение построено по слоистой архитектуре:

```
cmd/server/main.go        — точка входа, сборка зависимостей (DI), запуск сервера и шедулера
internal/
  models/                  — структуры данных, JSON-теги, валидация полей
  repositories/            — SQL-запросы (параметризованные), транзакции, ошибки БД
  services/                — бизнес-логика: auth, accounts, cards, credits, analytics,
                             интеграции с ЦБ РФ и SMTP
  handlers/                — HTTP-обработчики: валидация запросов, вызов сервисов, ответы
  middleware/              — JWT-аутентификация, логирование запросов
  routes/                  — маршрутизация (публичные/защищённые эндпоинты)
  scheduler/               — фоновый процесс обработки платежей по кредитам
  utils/                   — Луна-алгоритм, PGP/HMAC-хелперы, JSON-ответы
  config/                  — загрузка конфигурации из переменных окружения, логгер
migrations/001_init.sql    — схема базы данных
```

## Настройка и запуск

### 1. Переменные окружения

Скопируйте `.env.example` в `.env` и заполните значения (секреты JWT, PGP,
HMAC, данные SMTP и т.д.):

```bash
cp .env.example .env
```

### 2. Запуск через Docker Compose (рекомендуется)

```bash
docker compose up --build
```

Это поднимет PostgreSQL 17 (с автоматическим применением `migrations/001_init.sql`)
и сам API-сервис на порту `8080`.

### 3. Локальный запуск без Docker

Требуется установленный Go 1.23+ и работающий PostgreSQL 17 с расширением `pgcrypto`.

```bash
# Применить миграции
psql "$DATABASE_URL" -f migrations/001_init.sql

# Установить зависимости
go mod download

# Запустить сервер
go run ./cmd/server
```

## Тестирование API

После запуска сервиса (`http://localhost:8080`) можно проверить основные сценарии:

### Регистрация

```bash
curl -X POST http://localhost:8080/register \
  -H "Content-Type: application/json" \
  -d '{"username":"ivan123","email":"ivan@example.com","password":"Passw0rd"}'
```

### Аутентификация

```bash
curl -X POST http://localhost:8080/login \
  -H "Content-Type: application/json" \
  -d '{"email":"ivan@example.com","password":"Passw0rd"}'
```

Ответ содержит JWT-токен (`token`), который используется в заголовке
`Authorization: Bearer <token>` для всех защищённых эндпоинтов.

### Создание счёта

```bash
curl -X POST http://localhost:8080/accounts \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"currency":"RUB"}'
```

### Пополнение счёта

```bash
curl -X POST http://localhost:8080/accounts/<accountId>/deposit \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"amount":10000}'
```

### Перевод между счетами

```bash
curl -X POST http://localhost:8080/transfer \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"from_account_id":"<id1>","to_account_id":"<id2>","amount":500}'
```

### Выпуск карты

```bash
curl -X POST http://localhost:8080/cards \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"account_id":"<accountId>","cardholder_name":"IVAN IVANOV"}'
```

Номер карты и CVV возвращаются **только один раз**, в момент выпуска (CVV
хранится только в виде bcrypt-хеша и не может быть восстановлен).

### Оформление кредита

```bash
curl -X POST http://localhost:8080/credits \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"account_id":"<accountId>","principal":100000,"term_months":12}'
```

Если `interest_rate` не указана, ставка автоматически берётся как ключевая
ставка ЦБ РФ (через SOAP-запрос) плюс маржа банка (по умолчанию +5 п.п.).

### График платежей

```bash
curl http://localhost:8080/credits/<creditId>/schedule \
  -H "Authorization: Bearer <token>"
```

### Аналитика

```bash
curl http://localhost:8080/analytics \
  -H "Authorization: Bearer <token>"
```

### Прогноз баланса

```bash
curl "http://localhost:8080/accounts/<accountId>/predict?days=30" \
  -H "Authorization: Bearer <token>"
```

## Эндпоинты

### Публичные

| Метод | Путь        | Описание                |
|-------|-------------|--------------------------|
| POST  | `/register` | Регистрация пользователя |
| POST  | `/login`    | Аутентификация (JWT)     |

### Защищённые (требуют `Authorization: Bearer <token>`)

| Метод | Путь                                  | Описание                                  |
|-------|---------------------------------------|--------------------------------------------|
| POST  | `/accounts`                           | Создать счёт                                |
| GET   | `/accounts`                           | Список счетов пользователя                  |
| GET   | `/accounts/{accountId}`               | Информация о счёте                          |
| POST  | `/accounts/{accountId}/deposit`       | Пополнение баланса                          |
| POST  | `/accounts/{accountId}/withdraw`      | Списание средств                            |
| GET   | `/accounts/{accountId}/transactions`  | История операций                            |
| GET   | `/accounts/{accountId}/predict`       | Прогноз баланса (`?days=N`, до 365)         |
| GET   | `/accounts/{accountId}/cards`         | Список карт счёта (маскированные номера)    |
| GET   | `/accounts/{accountId}/credits`       | Список кредитов счёта                       |
| POST  | `/transfer`                           | Перевод между счетами                       |
| POST  | `/cards`                              | Выпустить виртуальную карту                 |
| GET   | `/cards/{cardId}`                     | Просмотр карты (с расшифровкой для владельца) |
| POST  | `/cards/pay`                          | Оплата картой (проверка CVV)                |
| POST  | `/credits`                            | Оформить кредит                             |
| GET   | `/credits/{creditId}/schedule`        | График платежей по кредиту                  |
| GET   | `/analytics`                          | Аналитика доходов/расходов и кредитной нагрузки |

## Безопасность

- Пароли хешируются с помощью **bcrypt**.
- CVV карты хешируется с помощью **bcrypt** (не подлежит восстановлению).
- Номер карты и срок действия шифруются **PGP** (симметричное шифрование с
  паролем `PGP_PASSPHRASE`) и хранятся в БД в зашифрованном виде.
- Для номера карты дополнительно хранится **HMAC-SHA256**-дайджест, который
  проверяется при расшифровке для контроля целостности.
- Все SQL-запросы параметризованы для защиты от SQL-инъекций.
- JWT-токены подписываются секретом `JWT_SECRET` и действительны 24 часа.
- Middleware проверяет права доступа к ресурсам (счетам, картам, кредитам) —
  доступ разрешён только владельцу.

## Шедулер

Каждые `SCHEDULER_INTERVAL_HOURS` часов (по умолчанию 12) фоновый процесс
проверяет просроченные платежи по кредитам:

- если на счету достаточно средств — платёж списывается, помечается как
  оплаченный, отправляется email-уведомление;
- если средств недостаточно — платёж помечается как просроченный, начисляется
  штраф `+OVERDUE_PENALTY_PERCENT%` (по умолчанию 10%) от суммы платежа,
  отправляется уведомление о просрочке.

## Ограничения

- Поддерживается только валюта **RUB**.
- Максимальный период прогноза баланса — **365 дней**.
