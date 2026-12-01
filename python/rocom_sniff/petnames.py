"""petnames: 轻量种族号→名称查询(由 pets.json/eggs.json 预生成的 TSV)。"""
from __future__ import annotations

import os

_DATA_DIR = os.path.join(os.path.dirname(__file__), "data")

# 种族号 → 精灵名。
Table: dict[int, str] = {}

# 物品配置号 → 蛋名。
Eggs: dict[int, str] = {}


def _load(path: str, into: dict[int, str]) -> None:
    try:
        with open(path, "r", encoding="utf-8") as fh:
            for line in fh:
                line = line.rstrip("\r\n")
                if not line:
                    continue
                id_s, sep, name = line.partition("\t")
                if not sep:
                    continue
                try:
                    key = int(id_s.strip())
                except ValueError:
                    continue
                into[key] = name.strip()
    except FileNotFoundError:
        pass


_load(os.path.join(_DATA_DIR, "names.tsv"), Table)
_load(os.path.join(_DATA_DIR, "eggs.tsv"), Eggs)
