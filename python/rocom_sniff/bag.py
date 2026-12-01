"""bag: 解析背包里的蛋(背包分页与孵蛋状态)。

游戏 proto schema 未知,字段号经抓包比对确定。
"""
from __future__ import annotations

import time
from dataclasses import dataclass, field

from . import pbwire


@dataclass
class Hatch:
    """一个孵蛋位(进行中的蛋)。"""
    egg: "Egg"
    end_at: float = 0.0  # unix 秒
    done: bool = False


@dataclass
class Egg:
    """一颗蛋(背包物品维度)。"""
    config_id: int = 0   # 物品配置号(Item_107240 → 107240)
    name: str = ""       # 展示名(由上层图鉴补全)
    count: int = 0       # 背包内数量
    slots: list[int] = field(default_factory=list)  # 花纹槽(孵蛋组别提示)
    total: int = 0       # 分页总数(仅解析分页时填写)
    page: int = 0
    raw: pbwire.Msg | None = None

    def key(self) -> str:
        """去重键:配置号 + 槽位签名(同配置不同花纹视为不同蛋)。"""
        return f"{self.config_id}|{slot_sig(self.slots)}"


def slot_sig(slots: list[int]) -> str:
    if not slots:
        return "-"
    return ".".join(str(v) for v in slots)


def parse_page(body: bytes) -> list[Egg]:
    """解析一页背包物品,挑出蛋类条目。"""
    m = pbwire.decode(body)
    out: list[Egg] = []
    for it in m.all(1):  # repeated Item
        if it.msg is None:
            continue
        e = match_egg(it.msg)
        if e is not None:
            out.append(e)
    return out


def match_egg(item: pbwire.Msg) -> Egg | None:
    """判断一个物品消息是否蛋:有 egg_data 子消息或槽位花纹特征。"""
    e = Egg()
    for f in item.fields:
        if f.num == 1 and f.kind == pbwire.Kind.VARINT:
            e.config_id = f.var
        elif f.num == 2 and f.kind == pbwire.Kind.VARINT:
            e.count = f.var
    ed = find_egg_data(item)
    if ed is None:
        return None
    e.slots = egg_slots(ed)
    e.raw = ed
    return e


def find_egg_data(item: pbwire.Msg) -> pbwire.Msg | None:
    """在物品消息里找 egg_data 子消息(常见字段号优先)。"""
    for num in (6, 10, 5, 7, 8):
        for f in item.all(num):
            if f.msg is not None and looks_like_egg_data(f.msg):
                return f.msg
    # 兜底:任何子消息带 3 个以上 varint 且有槽位特征
    for f in item.fields:
        if f.msg is not None and looks_like_egg_data(f.msg):
            return f.msg
    return None


def looks_like_egg_data(m: pbwire.Msg) -> bool:
    """egg_data 至少含组别/进度类 varint 字段。"""
    ints = sum(1 for f in m.fields if f.kind == pbwire.Kind.VARINT)
    return ints >= 2 and len(m.fields) <= 16


def egg_slots(ed: pbwire.Msg) -> list[int]:
    """取花纹槽字段(#1/#2/#3 之一为 packed 或重复 varint)。"""
    for num in (1, 2, 3):
        for f in ed.all(num):
            if f.kind in (pbwire.Kind.BYTES, pbwire.Kind.TEXT):
                vs = pbwire.packed_varints(f.raw)
                if 0 < len(vs) < 8:
                    return vs
            elif f.kind == pbwire.Kind.VARINT:
                return [f.var]
    return []


def sorted_fields(m: pbwire.Msg) -> str:
    """返回消息字段的调试摘要 "#1=3 #2=abc"。"""
    parts: list[str] = []
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT:
            parts.append(f"#{f.num}={f.var}")
        elif f.kind == pbwire.Kind.TEXT:
            parts.append(f"#{f.num}={f.text!r}")
        elif f.kind in (pbwire.Kind.FIXED32, pbwire.Kind.FIXED64):
            parts.append(f"#{f.num}=0x{f.var:x}")
        else:
            parts.append(f"#{f.num}=bytes({len(f.raw)})")
    parts.sort()
    return " ".join(parts)


class Round:
    """聚合一次全量拉取的背包分页,收齐 total 页后产出完整蛋列表。"""

    def __init__(self, total: int) -> None:
        self.total = total  # 未知传 0(按连续空页截断)
        self.pages: dict[int, list[Egg]] = {}

    def add_page(self, page: int, eggs: list[Egg]) -> None:
        self.pages[page] = eggs

    def complete(self) -> bool:
        if self.total == 0:
            return False
        return len(self.pages) >= self.total

    def collect(self) -> list[Egg]:
        """汇总所有页(按页序),展平蛋列表。"""
        out: list[Egg] = []
        for p in sorted(self.pages):
            out.extend(self.pages[p])
        return out


def page_info(body: bytes) -> tuple[int, int]:
    """从分页响应取 (total_pages, page_index)。"""
    m = pbwire.decode(body)
    total, _ = m.u64(2)
    page, _ = m.u64(3)
    return total, page


def parse_hatches(body: bytes) -> list[Egg]:
    """解析孵蛋状态响应。按内容特征在三种已知布局间择优。"""
    eggs = _parse_hatches_by_egg_data(body)
    if eggs:
        return eggs
    eggs = _parse_hatches_by_total(body)
    if eggs:
        return eggs
    return _parse_hatches_by_slots(body)


def _parse_hatches_by_total(body: bytes) -> list[Egg]:
    """顶层 #1=总数,#2=repeated 蛋。"""
    m = pbwire.decode(body)
    total, ok = m.u64(1)
    if not ok or total == 0 or total > 200:
        return []
    out: list[Egg] = []
    for f in m.all(2):
        if f.msg is None:
            continue
        e = _build_egg(f.msg)
        if e is not None:
            out.append(e)
    if len(out) != total:
        return []
    return out


def _parse_hatches_by_egg_data(body: bytes) -> list[Egg]:
    """顶层就是 repeated egg_data(带组别字段)。"""
    m = pbwire.decode(body)
    out: list[Egg] = []
    for f in m.fields:
        if f.msg is None:
            continue
        e = _build_egg(f.msg)
        if e is not None:
            out.append(e)
    return out


def _parse_hatches_by_slots(body: bytes) -> list[Egg]:
    """槽位结构,每个槽 = {idx, egg_data…}。"""
    m = pbwire.decode(body)
    out: list[Egg] = []
    for f in m.fields:
        if f.msg is None:
            continue
        for sf in f.msg.fields:
            if sf.msg is None:
                continue
            e = _build_egg(sf.msg)
            if e is not None:
                out.append(e)
    return out


def _build_egg(m: pbwire.Msg) -> Egg | None:
    """从孵蛋条目消息构造 Egg(配置号/槽位)。"""
    e = Egg()
    saw_int = 0
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT:
            saw_int += 1
            if f.num == 1:
                e.config_id = f.var
            elif f.num == 2:
                e.count = f.var
    if e.config_id == 0:
        # 有些布局配置号在别的字段号,取第一个大 varint
        for f in m.fields:
            if f.kind == pbwire.Kind.VARINT and f.var > 1000:
                e.config_id = f.var
                break
    if e.config_id == 0 or saw_int < 2:
        return None
    if not e.slots:
        e.slots = egg_slots(m)
    e.raw = m
    return e
