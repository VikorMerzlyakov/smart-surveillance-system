#!/bin/bash
echo "=========================================="
echo "  ЗАПУСК ВСЕХ ТЕСТОВ СИСТЕМЫ"
echo "=========================================="

echo ""
echo "1. Unit Tests (Python)..."
cd tests/unit
python3 -m pytest test_camera.py -v
cd ../..

echo ""
echo "2. Unit Tests (Go)..."
cd services/db-service && go test -v
cd ../api-gateway && go test -v
cd ../..

echo ""
echo "3. Integration Tests..."
python3 tests/integration/test_pipeline.py

echo ""
echo "=========================================="
echo "  ТЕСТИРОВАНИЕ ЗАВЕРШЕНО"
echo "=========================================="