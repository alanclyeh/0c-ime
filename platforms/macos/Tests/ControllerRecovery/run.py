"""Inject one warm IPC timeout without logging request or response payloads."""
import json
import pathlib
import selectors
import socket
import struct
import subprocess
import sys
import tempfile
import threading
import time


def frame(peer):
    def exact(size):
        data = b""
        while len(data) < size:
            chunk = peer.recv(size - len(data))
            if not chunk:
                raise EOFError
            data += chunk
        return data
    header = exact(4)
    size, = struct.unpack("<I", header)
    if not 0 < size <= 1 << 20:
        raise ValueError("frame size")
    return header + exact(size)


def stop_process(process, graceful):
    if process is None or process.poll() is not None:
        return
    if graceful:
        process.terminate()
    else:
        process.kill()
    try:
        process.wait(timeout=10 if graceful else 5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait(timeout=5)


with tempfile.TemporaryDirectory(prefix="caps-", dir="/private/tmp") as temporary:
    root = pathlib.Path(temporary)
    (root / "settings.json").write_text(json.dumps({"schema": 1, "selection": "statistical", "punctuation": False,
        "english_autocomplete": False, "mixed_input": False, "mode_memory": "shared", "start_mode": "zhuyin"}))
    target = str(root / "engine.sock")
    proxy = str(root / "proxy.sock")
    cold_proxy = str(root / "cold.sock")
    start_cold = root / "start-cold"
    fault = root / "fault"
    server = subprocess.Popen([sys.argv[1], "-socket", target, "-data", sys.argv[2], "-user", str(root / "user.json")],
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    # #219: per-field mode memory with right Shift, where Caps release used to force Zhuyin.
    native = root / "native"
    native.mkdir()
    (native / "settings.json").write_text(json.dumps({"schema": 1, "selection": "statistical", "punctuation": False,
        "english_autocomplete": False, "mixed_input": False, "mode_memory": "native", "start_mode": "zhuyin",
        "toggle_key": "right"}))
    native_target = str(native / "engine.sock")
    native_server = subprocess.Popen([sys.argv[1], "-socket", native_target, "-data", sys.argv[2], "-user", str(native / "user.json")],
                                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    # 倉頡三代：設定檔選了排列，按鍵從控制器一路送到引擎。
    cangjie = root / "cangjie"
    cangjie.mkdir()
    (cangjie / "settings.json").write_text(json.dumps({"schema": 1, "keyboard_layout": "cangjie",
        "mode_memory": "native", "start_mode": "zhuyin", "toggle_key": "right",
        "cjk_latin_space": True, "cjk_digit_space": True}))
    # 聯想用我的詞彙補完：送出「日月」提示「大」，接受後「月大」再提示「木」。
    (cangjie / "vocab.json").write_text(json.dumps({"format": 1, "version": 1, "words": [
        {"word": "日月大", "readings": ["ㄖˋ ㄩㄝˋ ㄉㄚˋ"], "source": "manual"},
        {"word": "月大木", "readings": ["ㄩㄝˋ ㄉㄚˋ ㄇㄨˋ"], "source": "manual"}]}, ensure_ascii=False), encoding="utf-8")
    cangjie_target = str(cangjie / "engine.sock")
    cangjie_server = subprocess.Popen([sys.argv[1], "-socket", cangjie_target, "-data", sys.argv[2], "-user", str(cangjie / "user.json")],
                                      stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    engines = [(server, target), (native_server, native_target), (cangjie_server, cangjie_target)]
    restart_cangjie = cangjie / "restart"
    test = None
    workers = []
    faults = []
    errors = []
    # #337：只記 key 請求的 digit_before（true／false／none），不記按鍵或其他內容；測試程式讀最後幾行。
    digit_log = root / "digit-before"
    digit_lock = threading.Lock()
    def note_digit_before(request):
        envelope = json.loads(request[4:])
        req = envelope.get("req") or {}
        if envelope.get("op") != "handle" or req.get("type") != "key":
            return
        value = req.get("digit_before")
        with digit_lock, digit_log.open("a") as log:
            log.write("none\n" if value is None else ("true\n" if value is True else "false\n"))
    def serve(client):
        try:
            with client, socket.socket(socket.AF_UNIX) as upstream:
                upstream.connect(target)
                while True:
                    request = frame(client)
                    if fault.exists():
                        fault.unlink()
                        faults.append(True)
                        # No payload is recorded or forwarded for this one request.
                        time.sleep(1.4)
                        return
                    note_digit_before(request)
                    upstream.sendall(request)
                    client.sendall(frame(upstream))
        except (EOFError, BrokenPipeError, ConnectionResetError):
            pass
        except Exception as error:
            errors.append(type(error).__name__)
    try:
        deadline = time.monotonic() + 10
        while not all(pathlib.Path(path).exists() for _, path in engines):
            if any(engine.poll() is not None for engine, _ in engines) or time.monotonic() > deadline:
                raise RuntimeError("isolated engine failed to start")
            time.sleep(0.02)
        with socket.socket(socket.AF_UNIX) as listener, socket.socket(socket.AF_UNIX) as cold_listener, selectors.DefaultSelector() as ready:
            listener.bind(proxy)
            listener.listen()
            ready.register(listener, selectors.EVENT_READ)
            cold_started = False
            test = subprocess.Popen([sys.argv[3], proxy, str(fault), cold_proxy, str(start_cold), native_target, str(digit_log), cangjie_target])
            deadline = time.monotonic() + 40
            while test.poll() is None:
                if time.monotonic() > deadline:
                    raise RuntimeError("controller test timed out")
                if not cold_started and start_cold.exists():
                    cold_listener.bind(cold_proxy)
                    cold_listener.listen()
                    ready.register(cold_listener, selectors.EVENT_READ)
                    cold_started = True
                if restart_cangjie.exists():  # 測試要求引擎原地重啟；旗標消失表示新引擎已在服務
                    stop_process(cangjie_server, True)
                    pathlib.Path(cangjie_target).unlink(missing_ok=True)
                    cangjie_server = subprocess.Popen(cangjie_server.args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                    engines[2] = (cangjie_server, cangjie_target)
                    while not pathlib.Path(cangjie_target).exists():
                        if cangjie_server.poll() is not None or time.monotonic() > deadline:
                            raise RuntimeError("restarted engine failed to start")
                        time.sleep(0.02)
                    restart_cangjie.unlink()
                for key, _ in ready.select(timeout=0.05):
                    client, _ = key.fileobj.accept()
                    worker = threading.Thread(target=serve, args=(client,), daemon=True)
                    workers.append(worker)
                    worker.start()
            for worker in workers:
                worker.join(timeout=3)
        if len(faults) != 2 or not cold_started or errors or any(worker.is_alive() for worker in workers):
            raise RuntimeError("fault control/cleanup failed")
        result = test.returncode
    finally:
        original_error = sys.exc_info()[1]
        cleanup_error = None
        # Try every child even if one cleanup fails; retain the original test
        # exception instead of replacing it with an unrelated cleanup failure.
        for process, graceful in ((test, False), *((engine, True) for engine, _ in engines)):
            try:
                stop_process(process, graceful)
            except Exception as error:
                cleanup_error = error
                print(f"test process cleanup failed: {type(error).__name__}", file=sys.stderr)
        if cleanup_error is not None and original_error is None:
            raise cleanup_error
    sys.exit(result)
