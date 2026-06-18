#!/bin/bash
echo "Запуск тестов DB Service..."
cd ../../services/db-service && go test -v
echo "Запуск тестов API Gateway..."
cd ../api-gateway && go test -v