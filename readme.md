# Online Shop

Учебный backend интернет-магазина на Go в микросервисной архитектуре.

Проект показывает полноценный backend: единая точка входа через `gateway`, отдельные доменные сервисы, внутренние gRPC-вызовы, PostgreSQL на каждый сервис, миграции, JWT-cookies, CSRF-защита и автоподновление сессии для защищенных запросов.

## Содержание

1. [Что реализовано](#что-реализовано)
2. [Технологии и стек](#технологии-и-стек)
3. [Архитектура](#архитектура)
4. [Структура репозитория](#структура-репозитория)
5. [Поток запроса](#поток-запроса)
6. [Запуск проекта](#запуск-проекта)
7. [Тесты](#тесты)
8. [Конфигурация .env](#конфигурация-env)
9. [API (через gateway)](#api-через-gateway)
10. [Безопасность](#безопасность)
11. [Надежность и производительность](#надежность-и-производительность)
12. [CI и качество разработки](#ci-и-качество-разработки)
13. [Ограничения текущей версии](#ограничения-текущей-версии)

## Что реализовано

- аутентификация и сессии через JWT cookies (`accessToken` + `refreshToken`).
- регистрация, login, refresh, logout.
- роли пользователей (`user`, `admin`) и проверка прав доступа.
- каталог товаров: список, карточка, поиск, admin CRUD.
- корзина пользователя: просмотр, добавление товара, удаление позиции, полная очистка.
- заказы: создание, просмотр, отмена пользователем, смена статуса администратором.
- внутренние gRPC-интеграции: `cart -> auth`, `catalog -> auth`, `order -> auth`, `order -> catalog`.
- при создании заказа `order` валидирует товары и списывает остатки через `catalog` по gRPC.
- CSRF middleware для mutating-запросов на внешнем API.
- unit и integration тесты для `auth`, `cart`, `catalog`, `order`.
- локальный запуск всей инфраструктуры через `docker compose`.

## Технологии и стек

- `Go 1.24.3` и `go.work` для мульти-модульного workspace.
- `Echo` как HTTP-фреймворк для gateway и сервисов.
- `gRPC` для внутренних синхронных вызовов между сервисами.
- `PostgreSQL 16` с отдельной базой на каждый домен.
- `GORM` для доступа к данным.
- `Docker Compose` для локальной оркестрации сервисов, БД, миграций и тестового окружения.
- `buf` для генерации gRPC-кода из `.proto` файлов.
- `GitHub Actions` для `go vet` и прогона тестов через compose.

## Архитектура

Сервисы:

- `gateway` - единая внешняя точка входа (`http://localhost:8080`), reverse proxy и применение общих middleware.
- `services/auth` - регистрация, login, refresh/logout, хранение и ротация refresh-токенов, HTTP + внутренний gRPC.
- `services/catalog` - товары, поиск, админские операции, внутренний gRPC для `order`.
- `services/cart` - корзина пользователя.
- `services/order` - создание и просмотр заказов, отмена, смена статусов.
- `pkg` - общий код: middleware, JWT, конфиг, логирование, DB helpers, gRPC clients/proto.

Ключевые архитектурные решения:

- каждый сервис работает только со своей БД.
- внешнее API собрано в `gateway`, внутренние доменные зависимости вынесены в gRPC.
- `auth` используется как инфраструктурный сервис для валидации/обновления сессии.
- `catalog` и `order` связаны синхронно только в точке создания заказа и списания остатков.
- миграции поднимаются как отдельные контейнеры и стартуют после готовности БД.

Схема взаимодействия:

```text
Client
  |
  v
gateway (:8080)
  |- /api/v1/auth/*    -> auth (HTTP)
  |- /api/v1/catalog/* -> catalog (HTTP)
  |- /api/v1/cart/*    -> cart (HTTP)
  `- /api/v1/orders/*  -> order (HTTP)

cart    --gRPC--> auth
catalog --gRPC--> auth
order   --gRPC--> auth
order   --gRPC--> catalog
```

## Структура репозитория

```text
.
├── docker-compose.yml                        # локальная оркестрация сервисов, БД, миграций и тестов
├── go.work
├── .env.example                              # шаблон переменных окружения
├── buf.yaml                                  # конфигурация buf
├── buf.gen.yaml                              # генерация Go/gRPC кода из proto
├── .github/workflows/ci.yml                  # CI: go vet + docker compose tests
├── gateway/                                  # внешний API gateway
│   ├── cmd/gateway/main.go                   # запуск gateway
│   ├── internal/config/                      # чтение env
│   ├── internal/httpserver/                  # proxy и маршрутизация внешнего API
│   ├── internal/middleware/                  # common middleware gateway
│   ├── Dockerfile
│   └── go.mod
├── services/
│   ├── auth/                                 # auth сервис: HTTP + gRPC
│   │   ├── cmd/auth/main.go
│   │   ├── db/migrations/
│   │   ├── internal/config/
│   │   ├── internal/grpcserver/
│   │   ├── internal/httpserver/
│   │   ├── internal/middleware/
│   │   ├── internal/models/
│   │   ├── internal/repo/
│   │   ├── internal/service/
│   │   ├── internal/transport/
│   │   ├── Dockerfile
│   │   └── go.mod
│   ├── cart/                                 # cart сервис
│   ├── catalog/                              # catalog сервис: HTTP + gRPC
│   └── order/                                # order сервис
└── pkg/                                      # общий код и контракты
    ├── authclient/                           # HTTP-клиент к auth
    ├── authgrpc/                             # auth proto + generated stubs + client
    ├── cataloggrpc/                          # catalog proto + generated stubs + client
    ├── config/
    ├── db/
    ├── hash/
    ├── jwt/
    ├── logging/
    ├── middleware/
    ├── tokens/
    └── util/
```

## Поток запроса

1. Клиент отправляет запрос в `gateway`.
2. Gateway применяет общие middleware: recover, request logging, secure headers, CSRF.
3. Запрос проксируется в нужный сервис по внешнему маршруту.
4. Если маршрут защищенный, сервис проверяет `accessToken`.
5. Если access token истек, `cart`/`catalog`/`order` могут попытаться обновить токены через `auth` по gRPC, используя `refreshToken` cookie.
6. Сервис выполняет свою бизнес-логику и работает только со своей БД.
7. Если нужна логика другого домена, используется внутренний gRPC-вызов.
8. Ответ возвращается клиенту обратно через `gateway`.

Пример для создания заказа:

1. `POST /api/v1/orders` приходит в `gateway`.
2. Gateway пропускает запрос через CSRF и proxy.
3. `order` проверяет пользователя через auth middleware.
4. `order` запрашивает в `catalog` данные о товарах и проверяет остатки.
5. `order` вызывает `catalog.DecrementStock`.
6. После успешного списания остатков заказ сохраняется в БД `order`.

## Запуск проекта

Требования:

- `Docker` и `Docker Compose`.
- свободный порт `8080`.
- для локального запуска тестов через compose дополнительных настроек не нужно, если используется `.env.example`.

1. Скопировать переменные окружения:

```bash
cp .env.example .env
```

2. Поднять проект:

```bash
docker compose up --build -d
```

3. Внешняя точка входа после старта:

```text
http://localhost:8080
```


## Тесты

В репозитории есть unit и integration тесты для всех основных сервисов:

- `services/auth/internal/service/auth_test.go`
- `services/auth/internal/integration/auth_test.go`
- `services/cart/internal/service/cart_test.go`
- `services/cart/internal/integration/cart_test.go`
- `services/catalog/internal/service/catalog_test.go`
- `services/catalog/internal/integration/catalog_test.go`
- `services/order/internal/service/order_test.go`
- `services/order/internal/integration/order_test.go`

Основной способ запуска:

```bash
docker compose run --rm tests
```

Что делает контейнер `tests`:

- поднимает отдельные test PostgreSQL базы для `auth`, `cart`, `catalog`, `order`.
- запускает `go test -v -race -count=1` по всем сервисам.
- использует переменные `*_TEST_DATABASE_URL` из `.env`.

## Конфигурация `.env`

Проект использует один корневой `.env`.

Назначение групп переменных:

- JWT/refresh secrets - подпись access и refresh токенов.
- `*_DATABASE_URL` - подключения сервисов к основным БД.
- `*_TEST_DATABASE_URL` - подключения integration-тестов к отдельным test БД.
- `*_INTERNAL_URL` - HTTP-адреса для gateway внутри docker network.
- `*_GRPC_ADDR` / `*_GRPC_BIND_ADDR` - внутренние gRPC-адреса для service-to-service вызовов.

## API (через gateway)

Базовый URL:

```text
http://localhost:8080
```

### Auth

- `POST /api/v1/auth/register` - регистрация пользователя.
- `POST /api/v1/auth/login` - логин и выдача `accessToken`/`refreshToken` cookies.
- `POST /api/v1/auth/refresh` - обновление токенов по refresh cookie.
- `POST /api/v1/auth/logout` - завершение текущей сессии.

### Catalog

- `GET /api/v1/catalog/products` - список товаров с пагинацией.
- `GET /api/v1/catalog/products/:id` - карточка товара.
- `GET /api/v1/catalog/products/search?q=...&page=1&size=10` - поиск по товарам.
- `POST /api/v1/catalog/products` - создание товара (`admin`).
- `PATCH /api/v1/catalog/products/:id` - частичное обновление товара (`admin`).
- `DELETE /api/v1/catalog/products/:id` - удаление товара (`admin`).

### Cart

- `GET /api/v1/cart` - текущая корзина пользователя.
- `POST /api/v1/cart` - добавить товар в корзину.
- `DELETE /api/v1/cart/items` - удалить одну позицию из корзины.
- `DELETE /api/v1/cart` - очистить корзину.

### Orders

- `GET /api/v1/orders` - список заказов текущего пользователя.
- `GET /api/v1/orders/:id` - детали заказа.
- `POST /api/v1/orders` - создать заказ.
- `POST /api/v1/orders/:id/cancel` - отменить заказ.
- `PATCH /api/v1/orders/:id` - изменить статус заказа (`admin`).

### Health

- `GET /health/live` - liveness check.
- `GET /health/ready` - readiness check.

## Безопасность

### JWT и сессии

- access token хранится в cookie `accessToken`.
- refresh token хранится в cookie `refreshToken`.
- refresh токены ротируются и хранятся в БД в хешированном виде.
- HTTP `refresh` обновляет cookies и возвращает технический ответ без токенов в body.
- `auth` умеет обновлять пару токенов как по внешнему HTTP endpoint, так и через внутренний gRPC для сервисов.

### Роли и доступ

- пользовательская роль определяется из claims.
- admin-операции каталога и смена статусов заказов ограничены middleware.
- защищенные маршруты в `cart`, `catalog` и `order` используют auth middleware с auto-refresh.

### CSRF

- CSRF включен на уровне `gateway`.
- для mutating-запросов используется пара `XSRF-TOKEN` cookie + `X-CSRF-Token` header.
- включена проверка same-origin.
- login/register/refresh и health endpoints исключены из проверки через `SkipPaths`.

Локальная проверка mutating-запросов через Postman:

- сначала выполнить `GET` через `gateway`, чтобы получить cookie `XSRF-TOKEN`, например `GET /api/v1/catalog/products`.
- для `POST`, `PATCH`, `PUT`, `DELETE` отправлять cookie `XSRF-TOKEN` обратно и дублировать его значение в header `X-CSRF-Token`.
- для JSON-body указывать `Content-Type: application/json`, а `Origin` передавать в клиентах, где он не выставляется автоматически.
- для защищенных маршрутов сначала пройти `login`, далее access и refresh токены автоматически будут подставляться в куки.

## Надежность и производительность

В проекте уже есть несколько практичных решений, которые важны для backend разработки.

Изоляция и масштабируемость:

- домены вынесены в отдельные сервисы с собственными БД.
- нагрузка и отказ одного домена меньше влияют на остальные.
- gateway отделяет внешний API от внутренней сервисной топологии.

Работа с БД:

- сервисы инициализируют подключение с таймаутом и проверкой доступности БД.
- каждая БД ограничивает макисмальное количество соедений и максимальное количество открытых соединений.
- используются отдельные миграции на каждый сервис.
- в каталоге добавлены индексы и FTS/TRGM поиск по товарам.

HTTP/gRPC слой:

- для HTTP-серверов настроены `ReadTimeout`, `WriteTimeout`, `ReadHeaderTimeout`.
- внутренние взаимодействия сервисов вынесены в gRPC-клиенты.
- у PostgreSQL контейнеров есть `healthcheck`, а сервисы зависят от успешного запуска миграций.

## CI и качество разработки

В репозитории уже настроен базовый CI: `.github/workflows/ci.yml`.

Он делает две вещи:

- запускает `go vet` отдельно для `gateway`, `pkg`, `services/auth`, `services/cart`, `services/catalog`, `services/order`.
- запускает тесты через `docker compose --env-file .env.example run --rm tests`.

## Ограничения текущей версии

- между `order` и `catalog` сейчас реализована простая best-effort компенсация остатков.
- при ошибке сохранения заказа после `DecrementStock` сервис `order` пытается вызвать `IncrementStock`, и при отмене заказа также возвращает stock обратно.
- это снижает риск рассинхронизации, но не дает строгих гарантий и все еще остается осознанным допущением текущей версии.
