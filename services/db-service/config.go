package main

import "os"

type Config struct {
	DBUrl       string
	KafkaBroker string
	GrpcPort    string
	KafkaTopic  string
}

func LoadConfig() *Config {
	return &Config{
		DBUrl:       getEnv("DATABASE_URL", "host=localhost port=5432 user=surveillance_user password=1234 dbname=surveillance_db sslmode=disable"),
		KafkaBroker: getEnv("KAFKA_BROKER", "localhost:9092"),
		GrpcPort:    getEnv("GRPC_PORT", ":50053"),
		KafkaTopic:  getEnv("KAFKA_TOPIC", "face_events"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}