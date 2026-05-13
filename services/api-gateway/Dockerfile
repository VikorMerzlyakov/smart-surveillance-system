# Этап 1: Сборка
FROM golang:1.21-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git protoc protobuf-dev

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
RUN protoc --go_out=. --go-grpc_out=. proto/db.proto

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /api-gateway .

# Этап 2: Финальный образ
FROM alpine:latest

WORKDIR /root/

COPY --from=builder /api-gateway .
# Копируем статические файлы (HTML), если они есть
COPY static ./static 

EXPOSE 8080

CMD ["./api-gateway"]