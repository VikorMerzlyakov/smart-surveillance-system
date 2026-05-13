# Этап 1: Сборка
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Устанавливаем необходимые системные зависимости для компиляции
RUN apk add --no-cache git protoc protobuf-dev

# Копируем go.mod и go.sum
COPY go.mod go.sum ./
RUN go mod download

# Копируем proto файлы и генерируем код
COPY proto ./proto
RUN protoc --go_out=. --go-grpc_out=. proto/db.proto

# Копируем исходный код Go
COPY . .

# Собираем бинарный файл
RUN CGO_ENABLED=0 GOOS=linux go build -o /db-service .

# Этап 2: Финальный образ
FROM alpine:latest

WORKDIR /root/

# Копируем бинарник из builder
COPY --from=builder /db-service .

# Открываем порт
EXPOSE 50053

# Запуск
CMD ["./db-service"]