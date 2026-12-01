"""petinfo: 加载 assets/data 下的宠物/蛋数据(wiki 抓取),提供图鉴查询。"""
from __future__ import annotations

import csv
import io
import json
import os
import re
from dataclasses import dataclass, field

DATA_DIR = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                        "assets", "data")

_ICON_NUM_RE = re.compile(r"(\d+)\.(?:png|webp|jpg)$")
_SEP_CHARS = "/、,,;;|+"


@dataclass
class Pet:
    """一只精灵的图鉴条目。"""
    no: str = ""        # 唯一编号 pet_000004
    dex: str = ""       # 图鉴编号 001
    name: str = ""
    elem: str = ""
    egg_group: str = ""
    group_id: str = ""
    stage: str = ""
    form: str = ""
    icon_file: str = ""  # PetAvatar_3004.png
    icon_url: str = ""
    page: str = ""


@dataclass
class Egg:
    """一颗蛋的图鉴条目。"""
    no: str = ""
    name: str = ""      # 点点的蛋
    pet: str = ""       # 可孵化精灵
    elem: str = ""
    icon_file: str = ""  # Item_107240.png
    icon_url: str = ""
    how: str = ""
    desc: str = ""


@dataclass
class Range:
    """一段图鉴编号的显示名(pet_ranges.txt)。"""
    lo: int
    hi: int
    name: str


class DB:
    """加载完成的数据集。"""

    def __init__(self) -> None:
        self.pets: dict[int, Pet] = {}       # 按图标编号(即种族号)
        self.pets_by_no: dict[str, Pet] = {}
        self.eggs: dict[int, Egg] = {}       # 按图标编号(物品配置号)
        self.groups: list[str] = []          # 孵蛋组别名
        self.ranges: list[Range] = []
        self.icon_count = 0

    def icon_count_(self) -> int:
        return self.icon_count

    def pet_count(self) -> int:
        return len(self.pets)

    def egg_count(self) -> int:
        return len(self.eggs)

    def avatar_of_species(self, species: int) -> Pet | None:
        """按种族号(图标编号)查精灵。"""
        return self.pets.get(species)

    def pet_by_no(self, no: str) -> Pet | None:
        return self.pets_by_no.get(no)

    def avatar_url(self, species: int) -> str:
        p = self.pets.get(species)
        return p.icon_url if p else ""

    def egg_of(self, config_id: int) -> Egg | None:
        return self.eggs.get(config_id)

    def egg_icon_url(self, config_id: int) -> str:
        e = self.eggs.get(config_id)
        return e.icon_url if e else ""

    def ranges_(self) -> list[Range]:
        return self.ranges

    def range_of(self, species: int) -> str:
        """返回种族号所在段名(无命中返回空)。"""
        for r in self.ranges:
            if r.lo <= species <= r.hi:
                return r.name
        return ""

    def groups_(self) -> list[str]:
        return self.groups


def _read_json(name: str, root: str | None = None) -> object:
    base = root or DATA_DIR
    with open(os.path.join(base, name), "r", encoding="utf-8") as fh:
        return json.load(fh)


def _icon_number(icon_file: str) -> int:
    """从图标文件名取编号,如 PetAvatar_3004.png → 3004。"""
    m = _ICON_NUM_RE.search(icon_file)
    if not m:
        return 0
    return int(m.group(1))


def _split_list(s: str) -> list[str]:
    """按分隔符切属性列表,如 "火/水" → [火, 水]。"""
    s = s.strip()
    if not s:
        return []
    out = []
    buf: list[str] = []
    for ch in s:
        if ch in _SEP_CHARS:
            item = "".join(buf).strip()
            if item:
                out.append(item)
            buf = []
        else:
            buf.append(ch)
    item = "".join(buf).strip()
    if item:
        out.append(item)
    return out


def _read_groups(root: str | None = None) -> list[str]:
    base = root or DATA_DIR
    path = os.path.join(base, "egg_groups.csv")
    if not os.path.exists(path):
        return []
    out: list[str] = []
    with open(path, "r", encoding="utf-8", newline="") as fh:
        for i, row in enumerate(csv.reader(fh)):
            if i == 0 or not row or not row[0].strip():
                continue
            out.append(row[0])
    return out


def _read_ranges(root: str | None = None) -> list[Range]:
    base = root or DATA_DIR
    path = os.path.join(base, "pet_ranges.txt")
    if not os.path.exists(path):
        return []
    out: list[Range] = []
    with open(path, "r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            seg = line.split()
            if len(seg) < 2:
                continue
            bounds = seg[0].split("-", 1)
            if len(bounds) != 2:
                continue
            try:
                lo, hi = int(bounds[0]), int(bounds[1])
            except ValueError:
                continue
            out.append(Range(lo, hi, seg[1]))
    out.sort(key=lambda r: r.lo)
    return out


def load(root: str | None = None) -> DB:
    """从 assets/data 目录加载数据(可用 root 覆盖目录)。

    JSON 键为 wiki 抓取时的中文字段名(唯一编号/精灵名/图标文件…)。
    """
    db = DB()
    for obj in _read_json("pets.json", root):
        p = Pet(
            no=str(obj.get("唯一编号", "")),
            dex=str(obj.get("图鉴编号", "")),
            name=str(obj.get("精灵名", "")),
            elem=str(obj.get("属性", "")),
            egg_group=str(obj.get("孵蛋组别", "")),
            group_id=str(obj.get("蛋组ID", "")),
            stage=str(obj.get("阶数", "")),
            form=str(obj.get("形态", "")),
            icon_file=str(obj.get("图标文件", "")),
            icon_url=str(obj.get("图标URL", "")),
            page=str(obj.get("精灵页", "")),
        )
        n = _icon_number(p.icon_file)
        if n == 0:
            continue
        db.pets[n] = p
        db.pets_by_no[p.no] = p
    for obj in _read_json("eggs.json", root):
        e = Egg(
            no=str(obj.get("唯一编号", "")).strip(),
            name=str(obj.get("蛋名", "")),
            pet=str(obj.get("可孵化精灵", "")),
            elem=str(obj.get("属性", "")),
            icon_file=str(obj.get("图标文件", "")),
            icon_url=str(obj.get("图标URL", "")),
            how=str(obj.get("获取方式", "")),
            desc=str(obj.get("描述", "")),
        )
        n = _icon_number(e.icon_file)
        if n == 0:
            continue
        db.eggs[n] = e
    base = root or DATA_DIR
    try:
        db.icon_count = sum(
            1 for name in os.listdir(base)
            if os.path.isfile(os.path.join(base, name)))
    except OSError:
        pass
    db.groups = _read_groups(root)
    db.ranges = _read_ranges(root)
    return db


_load_default: DB | None = None


def load_default() -> DB:
    """进程级单例(等价 Go 侧 LoadEmbedded)。"""
    global _load_default
    if _load_default is None:
        _load_default = load()
    return _load_default
