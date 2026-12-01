"""dump: 调试落盘:原始消息与展示行的二进制/文本双格式记录。"""
from __future__ import annotations

import json
import logging
import os
import struct
import threading
import time

from rocom_sniff import opname, sniff

from .settings import exe_path

log = logging.getLogger("rocom.overlay.dump")

_BIN_MAGIC = b"ROCDUMP1"


class CaptureDumper:
    """记录消息流(可选开启)。"""

    def __init__(self, dir_path: str) -> None:
        self.dir = dir_path
        self._mu = threading.Lock()
        self._id = 0
        self._txt = open(os.path.join(dir_path, "capture.txt"),
                         "w", encoding="utf-8")
        self._bin = open(os.path.join(dir_path, "capture.bin"), "wb")
        self._rows = open(os.path.join(dir_path, "rows.txt"), "w", encoding="utf-8")
        self._txt.write(f"# rocom overlay dump {time.strftime('%Y-%m-%dT%H:%M:%S')}\n")
        self._txt.flush()
        self._bin.write(_BIN_MAGIC)

    def on_msg(self, m) -> None:
        """记录一条消息(文本 + 二进制)。"""
        if self is None:
            return
        with self._mu:
            self._id += 1
            ts = int(m.time * 1000)
            self._txt.write(f"{self._id} {m.direction} "
                            f"{opname.lookup(m.opcode)} body={len(m.app_body)}\n")
            buf = bytearray()
            buf += struct.pack("<QQ", self._id, ts)
            buf += struct.pack("<H", m.opcode)
            buf += bytes([m.direction])
            buf += struct.pack("<I", len(m.app_body))
            buf += m.app_body
            self._bin.write(bytes(buf))

    def on_rows(self, rows: list[str]) -> None:
        """记录一次渲染行。"""
        with self._mu:
            self._rows.write(f"---- {time.strftime('%H:%M:%S')}\n")
            for r in rows:
                self._rows.write(r + "\n")

    def close(self) -> None:
        with self._mu:
            for f in (self._txt, self._bin, self._rows):
                try:
                    f.close()
                except OSError:
                    pass


def start_debug_dump(st) -> CaptureDumper | None:
    """在设置开启时创建落盘目录与文件。"""
    if not st.dump:
        return None
    dir_path = os.path.join(exe_path("dump"), time.strftime("%Y%m%d-%H%M%S"))
    try:
        os.makedirs(dir_path, exist_ok=True)
        d = CaptureDumper(dir_path)
        log.info("调试落盘开启: %s", dir_path)
        return d
    except OSError as e:
        log.warning("落盘初始化失败: %s", e)
        return None


def debug_loop(col, d: CaptureDumper | None, stop: threading.Event) -> None:
    """周期性输出统计日志(阻塞,放线程里跑)。"""
    import time as _t
    while not stop.wait(30.0):
        w = col.world_view()
        log.info("消息 %d 密钥 %d 战斗 %d 场景人数 %d",
                 w.stats.get("msg", 0), w.stats.get("keys", 0),
                 w.stats.get("battle", 0), w.home.count)
        if d is not None:
            d.on_rows([f"{k}={v}" for k, v in sorted(w.stats.items())])
