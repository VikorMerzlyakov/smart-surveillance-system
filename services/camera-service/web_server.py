import os
import cv2
import grpc
import logging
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

def create_app(recognizer_instance, db_addr='localhost:50053'):
    app = Flask(__name__)
    
    # Глобальная переменная для стриминга (будет обновляться из main.py)
    # Чтобы избежать circular imports, используем простой список-контейнер или атрибут объекта
    app.config['LATEST_FRAME'] = None
    app.config['FRAME_LOCK'] = None # Будет установлен извне

    @app.route('/add-face', methods=['POST'])
    def add_face_http():
        if 'image' not in request.files or 'name' not in request.form:
            return jsonify({"success": False, "message": "No image or name provided"}), 400
        
        file = request.files['image']
        name = request.form['name']
        
        file_content = file.read()
        
        # Используем метод распознавателя для обработки картинки
        encoding_bytes = recognizer_instance.process_uploaded_image(file_content)
        
        if encoding_bytes is None:
             return jsonify({"success": False, "message": "Invalid image or no face found"}), 400

        try:
            with grpc.insecure_channel(db_addr) as channel:
                stub = db_pb2_grpc.DatabaseServiceStub(channel)
                response = stub.AddKnownFace(db_pb2.AddKnownFaceRequest(name=name, encoding=encoding_bytes))
                if response.success:
                    # Обновляем кэш распознавателя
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
                # Берем lock и frame из конфига приложения
                lock = app.config.get('FRAME_LOCK')
                frame = app.config.get('LATEST_FRAME')
                
                if lock and frame is not None:
                    with lock:
                        # Копируем кадр, чтобы не блокировать основной поток надолго
                        current_frame = frame.copy()
                    
                    ret, buffer = cv2.imencode('.jpg', current_frame, [int(cv2.IMWRITE_JPEG_QUALITY), 70])
                    if ret:
                        frame_bytes = buffer.tobytes()
                        yield (b'--frame\r\n'
                               b'Content-Type: image/jpeg\r\n\r\n' + frame_bytes + b'\r\n')
                import time
                time.sleep(0.05)
                
        return Response(generate(), mimetype='multipart/x-mixed-replace; boundary=frame')

    return app