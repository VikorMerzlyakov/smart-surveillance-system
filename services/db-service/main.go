package main

import (
	"log"
	"net"

	pb "db-service/proto"
	"google.golang.org/grpc"
)

func main() {
	// 1. Загрузка конфигурации
	cfg := LoadConfig()

	// 2. Инициализация базы данных
	dbService := NewDatabase(cfg.DBUrl)
	defer dbService.Close()

	// 3. Запуск Kafka Consumer в отдельной горутине
	go StartKafkaConsumer(cfg.KafkaBroker, cfg.KafkaTopic, dbService.DB)

	// 4. Запуск gRPC Server
	lis, err := net.Listen("tcp", cfg.GrpcPort)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", cfg.GrpcPort, err)
	}

	s := grpc.NewServer()

	// Регистрируем наш сервис
	handler := &DatabaseServiceHandler{DB: dbService.DB}
	pb.RegisterDatabaseServiceServer(s, handler)

	log.Printf("gRPC сервер запущен на порту %s", cfg.GrpcPort)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}