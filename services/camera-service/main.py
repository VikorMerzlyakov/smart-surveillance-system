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
import web_server

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
logger = logging.getLogger(__name__)

KAFKA_BROKER = os.getenv('KAFKA_BROKER', 'localhost:9092')
DB_SERVICE_ADDR = os.getenv('DB_SERVICE_ADDR', 'localhost:50053')
TOPIC_NAME = 'face_events'

latest_frame = None
frame_lock = threading.Lock()

def main():
    global latest_frame, frame_lock
    
    logger.info("Запуск Camera Service...")
    
    producer = KafkaProducer(
        bootstrap_servers=[KAFKA_BROKER],
        value_serializer=lambda v: json.dumps(v).encode('utf-8')
    )

    recognizer = FaceRecognizer(db_addr=DB_SERVICE_ADDR)

    app = web_server.create_app(recognizer, db_addr=DB_SERVICE_ADDR)
    web_server.set_frame_source(globals(), frame_lock)

    def run_flask():
        logger.info("Запуск Web Server (Admin + Video) на порту 5000...")
        app.run(host='0.0.0.0', port=5000, threaded=True, use_reloader=False)

    flask_thread = threading.Thread(target=run_flask, daemon=True)
    flask_thread.start()
    
    time.sleep(2)

    cam_url = 'http://192.168.204.248:8080/video'
    logger.info(f"Подключение к камере: {cam_url}")
    
    cap = cv2.VideoCapture(cam_url)
    if not cap.isOpened():
        logger.warning("Камера недоступна!")
        while True:
            time.sleep(5)
            cap = cv2.VideoCapture(cam_url)
            if cap.isOpened(): break

    logger.info("Камера открыта. Начало обработки потока...")
    frame_count = 0

    try:
        while True:
            ret, frame = cap.read()
            # ЕСЛИ КАМЕРА ОТКЛЮЧИЛАСЬ
            if not ret:
                logger.warning("Связь с камерой потеряна. Генерирую заглушку...")
                
                # Создаем черный кадр
                h, w = 480, 640 # Стандартный размер, можно подстроить под твою камеру
                black_frame = np.zeros((h, w, 3), dtype=np.uint8)
                
                # Пишем текст "НЕТ СИГНАЛА"
                cv2.putText(black_frame, "NO SIGNAL", (w//2 - 150, h//2),
                            cv2.FONT_HERSHEY_SIMPLEX, 1, (0, 0, 255), 2)
                
                with frame_lock:
                    latest_frame = black_frame
                
                time.sleep(1) # Ждем секунду перед следующей попыткой
                continue

            frame_count += 1
            
            # 1. Рисуем индикатор жизни на текущем кадре
            cv2.circle(frame, (20, 20), 5, (0, 0, 255), -1)

            # Флаг, чтобы знать, обновили ли мы кадр рамками
            frame_updated = False

            # 2. Распознаем каждый 2-й кадр
            if frame_count % 2 == 0:
                faces = recognizer.recognize(frame)
                
                if faces: # Если лица найдены
                    for face in faces:
                        l, t, r, b = face['box']
                        name = face['name']
                        conf = face['confidence']
                        
                        color = (0, 255, 0) if name != "Unknown" else (0, 0, 255)
                        cv2.rectangle(frame, (l, t), (r, b), color, 3)
                        
                        display_name = "Unknown" if name == "Unknown" else name
                        text = f"{display_name} {conf:.2f}"
                        cv2.putText(frame, text, (l, t - 10),
                                    cv2.FONT_HERSHEY_SIMPLEX, 1.0, color, 2)
                        
                        event = {
                            "person_name": display_name,
                            "confidence": conf,
                            "timestamp": time.time()
                        }
                        try:
                            producer.send(TOPIC_NAME, value=event)
                            producer.flush()
                        except Exception as e:
                            logger.error(f"Ошибка Kafka: {e}")
                    
                    frame_updated = True # Мы нарисовали рамки!

            # 3. ВАЖНО: Обновляем latest_frame ТОЛЬКО если на кадре есть рамки
            # Или если прошло много времени (чтобы картинка не зависла навсегда, если лицо ушло)
            if frame_updated:
                with frame_lock:
                    latest_frame = frame.copy()
            
            # Опционально: если лицо ушло, можно иногда обновлять и чистый кадр, 
            # но для теста оставим только кадры с рамками.
            
            if frame_count % 100 == 0:
                gc.collect()

    except KeyboardInterrupt:
        logger.info("Остановка...")
    finally:
        cap.release()

if __name__ == "__main__":
    main()
