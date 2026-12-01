"""vault: 持久化已见过的账号(uid/名称/最近活跃),跨启动保留。"""
from __future__ import annotations

import json
import os
import threading
from dataclasses import dataclass, field
from datetime import datetime


@dataclass
class Entry:
    """一条账号记录。"""
    uid: str
    name: str = ""
    first: datetime = field(default_factory=datetime.now)
    last: datetime = field(default_factory=datetime.now)
    seen: int = 0

    def to_json(self) -> dict:
        return {
            "uid": self.uid,
            "name": self.name,
            "first": self.first.isoformat(timespec="seconds"),
            "last": self.last.isoformat(timespec="seconds"),
            "seen": self.seen,
        }

    @staticmethod
    def from_json(obj: dict) -> "Entry":
        return Entry(
            uid=str(obj.get("uid", "")),
            name=str(obj.get("name", "")),
            first=_parse_dt(obj.get("first")),
            last=_parse_dt(obj.get("last")),
            seen=int(obj.get("seen", 0)),
        )


def _parse_dt(v: object) -> datetime:
    if isinstance(v, str) and v:
        try:
            return datetime.fromisoformat(v)
        except ValueError:
            pass
    return datetime.now()


class Vault:
    """带落盘的账号库。"""

    def __init__(self, path: str) -> None:
        self._mu = threading.Lock()
        self._path = path
        self._m: dict[str, Entry] = {}
        self._dirty = False

    def ensure(self) -> None:
        """确保目录与文件存在并加载已有记录。"""
        with self._mu:
            d = os.path.dirname(self._path)
            if d:
                os.makedirs(d, exist_ok=True)
            try:
                with open(self._path, "r", encoding="utf-8") as fh:
                    entries = json.load(fh)
            except FileNotFoundError:
                return
            except (OSError, json.JSONDecodeError):
                return
            if isinstance(entries, list):
                for obj in entries:
                    if isinstance(obj, dict) and obj.get("uid"):
                        e = Entry.from_json(obj)
                        self._m[e.uid] = e
            self._dirty = False

    def get(self, uid: str) -> Entry | None:
        with self._mu:
            e = self._m.get(uid)
            return Entry(**e.__dict__) if e else None

    def active(self, limit: int) -> list[Entry]:
        """返回最近活跃(按 last 降序)的前 limit 条;limit<=0 表示全部。"""
        out = self.list()
        out.sort(key=lambda e: e.last, reverse=True)
        if limit > 0:
            out = out[:limit]
        return out

    def list(self) -> list[Entry]:
        """返回全部记录(按 uid 排序)。"""
        with self._mu:
            out = [Entry(**e.__dict__) for e in self._m.values()]
        out.sort(key=lambda e: e.uid)
        return out

    def touch(self, uid: str, name: str) -> None:
        """更新/插入一条账号记录(合并首次时间,seen 累加)。"""
        if not uid:
            return
        now = datetime.now()
        with self._mu:
            e = self._m.get(uid)
            if e is None:
                self._m[uid] = Entry(uid=uid, name=name, first=now, last=now, seen=1)
                self._dirty = True
                return
            if name and name != e.name:
                e.name = name
            e.last = now
            e.seen += 1
            self._dirty = True

    def save_dirty(self) -> None:
        """在有改动时把记录写回 JSON 文件。"""
        with self._mu:
            if not self._dirty:
                return
            entries = sorted(self._m.values(), key=lambda e: e.uid)
            data = [e.to_json() for e in entries]
            d = os.path.dirname(self._path)
            if d:
                os.makedirs(d, exist_ok=True)
            with open(self._path, "w", encoding="utf-8") as fh:
                json.dump(data, fh, ensure_ascii=False, indent=2)
            self._dirty = False
