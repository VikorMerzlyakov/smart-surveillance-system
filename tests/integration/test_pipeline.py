import requests
import psycopg2
import time
import sys
import os

API_URL = "http://localhost:8080"
DB_CONFIG = {
    "dbname": "surveillance_db",
    "user": "surveillance_user",
    "password": "1234",
    "host": "localhost"
}

def run_integration_test():
    print("🚀 Запуск интеграционного тестирования...")
    
    # 1. Проверка доступности API
    try:
        r = requests.get(f"{API_URL}/login")
        if r.status_code != 200:
            print("❌ API Gateway недоступен")
            return
        print("✅ API Gateway доступен")
    except:
        print("❌ Ошибка соединения с API Gateway")
        return

    # 2. Тест добавления лица (если есть тестовое фото)
    test_image_path = os.path.join(os.path.dirname(__file__), '../data/test_face.jpg')
    if os.path.exists(test_image_path):
        print("📸 Тест добавления лица...")
        session = requests.Session()
        session.post(f"{API_URL}/login", data={'username': 'admin', 'password': '12345'})
        
        with open(test_image_path, 'rb') as f:
            resp = session.post(f"{API_URL}/api/add-face", 
                                files={'image': ('test.jpg', f)}, 
                                data={'name': 'AutoTestUser'})
        
        if resp.status_code == 200:
            print("✅ Лицо успешно отправлено в систему")
            
            # 3. Проверка БД
            time.sleep(1) # Даем время на запись
            try:
                conn = psycopg2.connect(**DB_CONFIG)
                cur = conn.cursor()
                cur.execute("SELECT name FROM known_faces WHERE name = %s", ('AutoTestUser',))
                if cur.fetchone():
                    print("✅ Данные корректно сохранены в PostgreSQL")
                else:
                    print("⚠️ Лицо не найдено в БД (возможно, ошибка gRPC)")
                cur.close()
                conn.close()
            except Exception as e:
                print(f"❌ Ошибка проверки БД: {e}")
        else:
            print(f"⚠️ Ошибка добавления лица: {resp.text}")
    else:
        print("⚠️ Тестовое изображение не найдено, пропускаем шаг добавления лица")

    print("🏁 Интеграционное тестирование завершено.")

if __name__ == "__main__":
    run_integration_test()