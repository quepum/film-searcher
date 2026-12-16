# Film Searcher

Сервис на Go: синхронизирует фильмы с внешнего стенда в PostgreSQL, отдаёт их по HTTP/gRPC и предоставляет простой HTML-поиск по названию фильма и имени режиссёра.

## Быстрый старт: Docker Compose

Одна команда собирает образ приложения и поднимает каталог, PostgreSQL и Redis:

```bash
docker compose up --build
```

- веб-интерфейс: <http://localhost:8080/>;
- Swagger UI: <http://localhost:8080/swagger/index.html>.

Переопределить фильм-стенд при запуске:

```bash
MOVIE_BASE_URL=http://host.docker.internal:9000 docker compose up --build
```

## Веб-интерфейс

Откройте <http://localhost:8080/>. На странице есть форма с полем `name="q"`, методом `GET` и `action="/results"`.

Примеры запросов:

- <http://localhost:8080/results?q=Solaris> — поиск по названию;
- <http://localhost:8080/results?q=Tarkovsky> — поиск по имени режиссёра.

Страница результатов возвращает `Content-Type: text/html` и показывает найденные фильмы. Если ничего не найдено, выводится понятное сообщение. HTML-handler использует существующую бизнес-логику `SearchMovies`, отдельного поиска внутри него нет.

https://github.com/user-attachments/assets/0975c33b-534f-4f0d-83f5-780b9329f952

## Переменные окружения

| Переменная        | Обязательна | По умолчанию                | Назначение                          |
|-------------------|-------------|-----------------------------|-------------------------------------|
| `MOVIE_BASE_URL`  | нет         | `https://homeworksite.site` | базовый URL фильм-стенда            |
| `HTTP_ADDR`       | нет         | `:8080`                     | адрес HTTP-сервера                  |
| `GRPC_ADDR`       | нет         | `:9090`                     | адрес gRPC-сервера                  |
| `DATABASE_URL`    | да          | —                           | DSN PostgreSQL                      |
| `REDIS_ADDR`      | да          | —                           | адрес Redis в формате `host:port`   |

## API

### HTML

```bash
curl "http://127.0.0.1:8080/"
curl "http://127.0.0.1:8080/results?q=Solaris"
```

- `GET /` — страница с формой поиска;
- `GET /results?q=...` — HTML-страница с результатами поиска.

### JSON HTTP

```bash
curl "http://127.0.0.1:8080/load-movies?from=1&to=3"
curl "http://127.0.0.1:8080/last-movie"
curl "http://127.0.0.1:8080/search?q=Solaris"
curl "http://127.0.0.1:8080/search?q=Andrei"
curl "http://127.0.0.1:8080/search?q=Tarkovsky"
curl "http://127.0.0.1:8080/search?q=SOLARIS"
```

- `/load-movies` — JSON-массив фильмов из диапазона `[from; to]`;
- `/last-movie` — последний фильм из PostgreSQL;
- `/search` — JSON-массив фильмов по ключевому слову;

```json
[
  {
    "id": 1,
    "title": "Solaris",
    "year": 1972,
    "director": "Andrei Tarkovsky",
    "genre": "science fiction",
    "duration_minutes": 167,
    "wikidata_id": "Q29658",
    "poster_image_url": "https://example.com/poster.jpg",
    "ratings": 8.5
  }
]
```

### gRPC

```bash
grpcurl -plaintext -proto proto/movie.proto 127.0.0.1:9090 movie.MovieService/GetLastMovie
grpcurl -plaintext -proto proto/movie.proto -d '{"from":1,"to":3}' 127.0.0.1:9090 movie.MovieService/LoadMovies
```

## Тесты

Запуск всех тестов:

```bash
go test ./...
```

Замер общего покрытия:

```bash
go test -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

Просмотр отчёта в браузере:

```bash
go tool cover -html=coverage.out
```

## Миграции

Миграции встроены в бинарник и применяются автоматически при старте приложения. Для ручного управления можно использовать `goose`:

```bash
goose -dir migrations postgres "$DATABASE_URL" status
goose -dir migrations postgres "$DATABASE_URL" up
```

## Локальный запуск без Docker

```bash
docker compose up -d postgres redis

export DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/movies?sslmode=disable'
export REDIS_ADDR='127.0.0.1:6379'
export MOVIE_BASE_URL='https://homeworksite.site'
export HTTP_ADDR='127.0.0.1:8080'
export GRPC_ADDR='127.0.0.1:9090'

go run ./cmd/server
```

После запуска откройте <http://127.0.0.1:8080/>.

## Kubernetes

### Предварительно

Собери образ:
   ```bash
   docker build -t film-searcher:latest .
   ```
   Для minikube/kind образ нужно загрузить в кластер:
   ```bash
   minikube image load film-searcher:latest
   # или
   kind load docker-image film-searcher:latest
   ```

### Применение манифестов

```bash
kubectl apply -f k8s/
kubectl get pods
kubectl get svc
kubectl get endpoints catalog-service
```

### Доступ к API и веб-интерфейсу

```bash
kubectl port-forward svc/catalog-service 8080:8080
```

Откройте <http://127.0.0.1:8080/> или проверьте API:

```bash
curl "http://127.0.0.1:8080/load-movies?from=1&to=3"
curl "http://127.0.0.1:8080/results?q=Solaris"
```

### Пример запроса при двух готовых репликах

```bash
$ kubectl get pods -l app=catalog-service
NAME                               READY   STATUS    RESTARTS
catalog-service-6f7b9c8d5-abcde    1/1     Running   0
catalog-service-6f7b9c8d5-fghij    1/1     Running   0

$ kubectl get endpoints catalog-service
NAME              ENDPOINTS                         AGE
catalog-service   10.1.0.12:8080,10.1.0.13:8080    1m

$ kubectl port-forward svc/catalog-service 8080:8080 &
$ curl -s "http://127.0.0.1:8080/load-movies?from=1&to=2"
[
  {"id":1,"title":"Solaris","year":1972,"director":"Andrei Tarkovsky"},
  {"id":2,"title":"Spirited Away","year":2001,"director":"Hayao Miyazaki"}
]
```

### Изменение числа реплик

```bash
kubectl scale deployment/catalog-service --replicas=3
kubectl get pods -l app=catalog-service
```

### Переопределение MOVIE_BASE_URL в Kubernetes

Значение по умолчанию задано в ConfigMap `catalog-config`. Переопределить:

```bash
kubectl set env deployment/catalog-service MOVIE_BASE_URL=http://mock-stand:9000
kubectl rollout status deployment/catalog-service
```

Или поправить ConfigMap и перезапустить:

```bash
kubectl edit configmap catalog-config
kubectl rollout restart deployment/catalog-service
```

### Удаление

```bash
kubectl delete -f k8s/
```
