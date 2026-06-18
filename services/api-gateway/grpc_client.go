package main

import (
	"log"
	"os"
	"time"

	pb "api-gateway/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	DBServiceConn *grpc.ClientConn
	DBClient      pb.DatabaseServiceClient
)

func InitGRPC() {
	addr := os.Getenv("DB_SERVICE_ADDR")
	if addr == "" {
		addr = DefaultGrpcAddr
	}

	var err error
	DBServiceConn, err = grpc.Dial(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
		grpc.WithTimeout(10*time.Second),
	)
	if err != nil {
		log.Fatalf("Не удалось подключиться к DB Service: %v", err)
	}
	DBClient = pb.NewDatabaseServiceClient(DBServiceConn)
	log.Printf("Подключено к DB Service: %s", addr)
}