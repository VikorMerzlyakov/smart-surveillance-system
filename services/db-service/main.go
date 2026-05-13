package main

import (
	"database/sql"
	"log"
	"net"
	"os"

	pb "db-service/proto"

	_ "github.com/lib/pq"
	"google.golang.org/grpc"
)

const (
	defaultDBUrl       = "host=localhost port=5432 user=surveillance_user password=1234 dbname=surveillance_db sslmode=disable"
	defaultKafkaBroker = "localhost:9092"
	defaultGrpcPort    = ":50053"
	kafkaTopic         = "face_events"
)

type App struct {
	DB *sql.DB
}

func NewApp() *App {
	return &App{}
}

func (a *App) InitializeDB() {
	var err error
	dbUrl := os.Getenv("DATABASE_URL")
	if dbUrl == "" {
		dbUrl = defaultDBUrl
	}

	a.DB, err = sql.Open("postgres", dbUrl)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}

	if err = a.DB.Ping(); err != nil {
		log.Fatalf("Ошибка пинга БД: %v", err)
	}

	log.Println("Подключение к PostgreSQL успешно.")

	// Создаем таблицы, если их нет
	a.createTables()
}

func (a *App) createTables() {
	createUsersTable := `
	CREATE TABLE IF NOT EXISTS users (
		id SERIAL PRIMARY KEY,
		username VARCHAR(50) UNIQUE NOT NULL,
		password_hash VARCHAR(255) NOT NULL,
		role VARCHAR(20) DEFAULT 'user'
	);`

	createKnownFacesTable := `
	CREATE TABLE IF NOT EXISTS known_faces (
		name VARCHAR(100) PRIMARY KEY,
		encoding BYTEA NOT NULL
	);`

	createEventsTable := `
	CREATE TABLE IF NOT EXISTS events (
		id SERIAL PRIMARY KEY,
		person_name VARCHAR(100),
		confidence FLOAT,
		timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		image_path TEXT
	);`

	tables := []string{createUsersTable, createKnownFacesTable, createEventsTable}
	for _, table := range tables {
		_, err := a.DB.Exec(table)
		if err != nil {
			log.Printf("Ошибка создания таблицы: %v", err)
		}
	}
	log.Println("Таблицы проверены/созданы.")
}

func (a *App) Run() {
	// 1. Запуск Kafka Consumer в отдельной горутине
	go func() {
		kafkaBroker := os.Getenv("KAFKA_BROKER")
		if kafkaBroker == "" {
			kafkaBroker = defaultKafkaBroker
		}
		StartKafkaConsumer(kafkaBroker, kafkaTopic, a.DB)
	}()

	// 2. Запуск gRPC Server
	grpcPort := os.Getenv("GRPC_PORT")
	if grpcPort == "" {
		grpcPort = defaultGrpcPort
	}

	lis, err := net.Listen("tcp", grpcPort)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", grpcPort, err)
	}

	s := grpc.NewServer()

	// Регистрируем наш сервис
	// DatabaseServiceHandler реализует интерфейс pb.DatabaseServiceServer
	handler := &DatabaseServiceHandler{DB: a.DB}
	pb.RegisterDatabaseServiceServer(s, handler)

	log.Printf("gRPC сервер запущен на порту %s", grpcPort)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

func main() {
	app := NewApp()
	app.InitializeDB()
	app.Run()
}
