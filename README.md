# Film Searcher

Сервис на Go: синхронизирует фильмы с внешнего стенда в PostgreSQL, отдаёт их по HTTP/gRPC.

## Быстрый старт: Docker Compose

Одна команда собирает образ приложения и поднимает каталог, PostgreSQL и Redis:

```bash
docker compose up --build
```

Swagger UI: <http://localhost:8080/swagger/index.html>.

Переопределить фильм-стенд при запуске:

```bash
MOVIE_BASE_URL=http://host.docker.internal:9000 docker compose up --build
```

## Переменные окружения

| Переменная        | Обязательна | По умолчанию                | Назначение                          |
|-------------------|-------------|-----------------------------|-------------------------------------|
| `MOVIE_BASE_URL`  | нет         | `https://homeworksite.site` | базовый URL фильм-стенда            |
| `HTTP_ADDR`       | нет         | `:8080`                     | адрес HTTP-сервера                  |
| `GRPC_ADDR`       | нет         | `:9090`                     | адрес gRPC-сервера                  |
| `DATABASE_URL`    | да          | —                           | DSN PostgreSQL                      |
| `REDIS_ADDR`      | да          | —                           | адрес Redis в формате `host:port`   |

## API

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

gRPC:

```bash
grpcurl -plaintext -proto proto/movie.proto 127.0.0.1:9090 movie.MovieService/GetLastMovie
grpcurl -plaintext -proto proto/movie.proto -d '{"from":1,"to":3}' 127.0.0.1:9090 movie.MovieService/LoadMovies
```

## Миграции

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

### Доступ к API

```bash
kubectl port-forward svc/catalog-service 8080:8080
curl "http://127.0.0.1:8080/load-movies?from=1&to=3"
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
