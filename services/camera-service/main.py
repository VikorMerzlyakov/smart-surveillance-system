import os
os.environ['FACE_RECOGNITION_MODELS'] = '/home/iktor/.face_recognition_models/models'
os.environ['OMP_NUM_THREADS'] = '1'

import cv2
import numpy as np
import json
import time
import logging
import threading
import gc
from kafka import KafkaProducer

from recognizer import FaceRecognizer
from web_server import create_app

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
logger = logging.getLogger(__name__)

# Конфигурация
KAFKA_BROKER = os.getenv('KAFKA_BROKER', 'localhost:9092')
DB_SERVICE_ADDR = os.getenv('DB_SERVICE_ADDR', 'localhost:50053')
TOPIC_NAME = 'face_events'

# Глобальные переменные для обмена кадрами между потоками
latest_frame = None
frame_lock = threading.Lock()

def main():
    logger.info("Запуск Camera Service...")
    
    # 1. Инициализация Kafka
    producer = KafkaProducer(
        bootstrap_servers=[KAFKA_BROKER],
        value_serializer=lambda v: json.dumps(v).encode('utf-8')
    )

    # 2. Создание распознавателя
    recognizer = FaceRecognizer(db_addr=DB_SERVICE_ADDR)

    # 3. Настройка Flask приложения
    app = create_app(recognizer, db_addr=DB_SERVICE_ADDR)
    # Передаем ссылки на глобальные переменные в конфиг Flask, чтобы web_server мог их читать
    app.config['LATEST_FRAME'] = latest_frame
    app.config['FRAME_LOCK'] = frame_lock

    # 4. Запуск Flask в отдельном потоке
    def run_flask():
        logger.info("Запуск Web Server (Admin + Video) на порту 5000...")
        app.run(host='0.0.0.0', port=5000, threaded=True, use_reloader=False)

    flask_thread = threading.Thread(target=run_flask, daemon=True)
    flask_thread.start()
    
    # Даем Flask время на старт
    time.sleep(2)

    # 5. Основной цикл камеры
    cam_url = 'http://192.168.0.246:8080/video'
    logger.info(f"Подключение к камере: {cam_url}")
    
    cap = cv2.VideoCapture(cam_url)
    if not cap.isOpened():
        logger.warning("Камера недоступна! Сервис работает в режиме Admin Only.")
        # Не выходим, а ждем подключения
        while True:
            time.sleep(5)
            logger.info("Попытка переподключения к камере...")
            cap = cv2.VideoCapture(cam_url)
            if cap.isOpened():
                logger.info("Камера подключена!")
                break

    logger.info("Камера открыта. Начало обработки потока...")
    frame_count = 0

    try:
        while True:
            ret, frame = cap.read()
            if not ret:
                time.sleep(0.1)
                continue

            frame_count += 1
            
            # Обновляем кадр для стриминга каждый кадр (или реже, если тормозит)
            with frame_lock:
                # Важно: сохраняем ссылку на объект, а не копию, если хотим экономить память, 
                # но для безопасности потоков лучше copy, если кадр обрабатывается долго.
                # Здесь просто присваиваем, так как OpenCV кадры изменяемы.
                # Для простоты оставим copy, чтобы веб-сервер не получил битый кадр во время отрисовки
                latest_frame_local = frame.copy() 
                # Обновляем глобальную переменную через конфиг app (ссылка на dict mutable)
                # Но проще использовать глобальную переменную напрямую, так как мы в одном процессе
                globals()['latest_frame'] = latest_frame_local

            # Распознавание каждый 2-й кадр для оптимизации
            if frame_count % 2 != 0:
                continue

            faces = recognizer.recognize(frame)

            for face in faces:
                # Отрисовка на оригинальном кадре (который уже скопирован для стрима выше, 
                # но здесь мы рисуем на текущем frame, который станет latest_frame на след. итерации)
                l, t, r, b = face['box']
                color = (0, 255, 0) if face['name'] != "Unknown" else (0, 0, 255)
                cv2.rectangle(frame, (l, t), (r, b), color, 2)
                cv2.putText(frame, f"{face['name']} {face['confidence']:.2f}", (l, t-10),
                            cv2.FONT_HERSHEY_SIMPLEX, 1.2, color, 3)

                if face['name'] != "Unknown":
                    event = {
                        "person_name": face['name'],
                        "confidence": face['confidence'],
                        "timestamp": time.time()
                    }
                    try:
                        producer.send(TOPIC_NAME, value=event)
                        producer.flush()
                        logger.info(f"Событие отправлено в Kafka: {face['name']}")
                    except Exception as e:
                        logger.error(f"Ошибка Kafka: {e}")

            # Принудительная очистка памяти
            if frame_count % 100 == 0:
                gc.collect()

    except KeyboardInterrupt:
        logger.info("Остановка сервиса...")
    finally:
        cap.release()

if __name__ == "__main__":
    main()