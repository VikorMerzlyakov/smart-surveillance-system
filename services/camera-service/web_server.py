import os
import cv2
import grpc
import logging
import time # Добавь импорт времени
from flask import Flask, request, jsonify, Response

# Импорт Proto
import sys
sys.path.append(os.path.dirname(os.path.abspath(__file__)))
try:
    from proto import db_pb2
    from proto import db_pb2_grpc
except ImportError:
    pass

logger = logging.getLogger(__name__)

# Глобальные переменные для доступа к кадру (будут установлены в main.py)
# Используем словарь-контейнер, чтобы избежать проблем с областью видимости
frame_container = {
    'latest_frame': None,
    'lock': None
}

def set_frame_source(frame_dict, lock_obj):
    """Функция для передачи ссылок на кадр и лок из main.py"""
    frame_container['latest_frame'] = frame_dict
    frame_container['lock'] = lock_obj

def create_app(recognizer_instance, db_addr='localhost:50053'):
    app = Flask(__name__)

    @app.route('/add-face', methods=['POST'])
    def add_face_http():
        if 'image' not in request.files or 'name' not in request.form:
            return jsonify({"success": False, "message": "No image or name provided"}), 400
        
        file = request.files['image']
        name = request.form['name']
        
        file_content = file.read()
        encoding_bytes = recognizer_instance.process_uploaded_image(file_content)
        
        if encoding_bytes is None:
             return jsonify({"success": False, "message": "Invalid image or no face found"}), 400

        try:
            with grpc.insecure_channel(db_addr) as channel:
                stub = db_pb2_grpc.DatabaseServiceStub(channel)
                response = stub.AddKnownFace(db_pb2.AddKnownFaceRequest(name=name, encoding=encoding_bytes))
                if response.success:
                    recognizer_instance.load_known_faces() 
                    return jsonify({"success": True, "message": "Face added and cache updated"}), 200
                else:
                    return jsonify({"success": False, "message": response.message}), 500
        except Exception as e:
            logger.error(f"gRPC error adding face: {e}")
            return jsonify({"success": False, "message": str(e)}), 500

    @app.route('/video_feed')
    def video_feed():
        def generate():
            while True:
                lock = frame_container.get('lock')
                frame_dict = frame_container.get('latest_frame')
                
                frame = None
                if frame_dict and 'latest_frame' in frame_dict:
                     frame = frame_dict['latest_frame']

                if lock and frame is not None:
                    with lock:
                        # НЕТ RESIZE! Просто сжимаем оригинальный кадр
                        # Качество 40 дает хороший баланс между скоростью и четкостью текста
                        ret, buffer = cv2.imencode('.jpg', frame, [int(cv2.IMWRITE_JPEG_QUALITY), 30])
                    
                    if ret:
                        frame_bytes = buffer.tobytes()
                        yield (b'--frame\r\n'
                               b'Content-Type: image/jpeg\r\n\r\n' + frame_bytes + b'\r\n')
                
                time.sleep(0.03) 
                
        headers = {
            'Cache-Control': 'no-cache, no-store, must-revalidate',
            'Pragma': 'no-cache',
            'Expires': '0'
        }
        return Response(generate(), mimetype='multipart/x-mixed-replace; boundary=frame', headers=headers)
    return app