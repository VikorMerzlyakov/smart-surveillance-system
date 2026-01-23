import subprocess
import sys
import os

def run_capture_service():
    result = subprocess.run(['python', 'scripts/capture-service-updated.py'], capture_output=True, text=True)
    if result.returncode != 0:
        print(f"Capture service failed: {result.stderr}", file=sys.stderr)
        return False
    return True

if __name__ == "__main__":
    output_path = sys.argv[1] if len(sys.argv) > 1 else "recording/latest.jpg"
    success = run_capture_service()
    if success:
        print("OK: capture and recognition completed.")
    else:
        print("Error: Capture or recognition failed.", file=sys.stderr)