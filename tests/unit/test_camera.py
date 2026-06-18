import sys
import os
import pytest
import numpy as np
import json
import time

# Добавляем путь к сервису, чтобы импортировать класс
sys.path.append(os.path.join(os.path.dirname(__file__), '../../services/camera-service'))

from recognizer import FaceRecognizer

@pytest.fixture(scope="module")
def recognizer():
    """Инициализируем распознаватель один раз для всех тестов"""
    # Примечание: Для теста нужен доступ к БД или можно замокать gRPC
    # Если БД недоступна, тесты могут упасть на этапе __init__
    try:
        return FaceRecognizer(db_addr="localhost:50053")
    except Exception as e:
        pytest.skip(f"Не удалось подключиться к БД для инициализации тестов: {e}")

def test_empty_image_detection(recognizer):
    """Тест: Черный кадр не должен содержать лиц"""
    black_frame = np.zeros((480, 640, 3), dtype=np.uint8)
    faces = recognizer.recognize(black_frame)
    assert isinstance(faces, list), "Результат должен быть списком"
    assert len(faces) == 0, "На черном кадре лиц быть не должно"

def test_kafka_event_structure():
    """Тест: Проверка формата JSON события"""
    event = {
        "person_name": "TestUser",
        "confidence": 0.99,
        "timestamp": time.time()
    }
    json_str = json.dumps(event)
    parsed = json.loads(json_str)
    
    assert "person_name" in parsed
    assert "confidence" in parsed
    assert parsed["confidence"] > 0 and parsed["confidence"] <= 1