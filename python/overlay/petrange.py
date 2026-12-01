"""petrange: 元素属性表与段位(range)解析。

elem_names 来自原程序 main.map.init.0 的真实数据。
"""
from __future__ import annotations


# 元素属性 ID → 名称。
ELEM_NAMES: dict[int, str] = {
    1: "普通", 2: "草", 3: "火", 4: "水", 5: "光", 6: "地", 7: "冰",
    8: "龙", 9: "电", 10: "毒", 11: "虫", 12: "武", 13: "翼", 14: "萌",
    15: "幽", 16: "恶", 17: "机械", 18: "幻", 19: "首领", 20: "巨兽",
    21: "黑魔法", 22: "异核", 23: "污染", 24: "奇异",
}


def elem_of(eid: int) -> str:
    """元素显示名。"""
    return ELEM_NAMES.get(eid, "")


class RangeEntry:
    """一段编号/数值区间与显示名。"""

    __slots__ = ("lo", "hi", "name")

    def __init__(self, lo: int, hi: int, name: str) -> None:
        self.lo = lo
        self.hi = hi
        self.name = name


def parse_pet_ranges_text(text: str) -> list[RangeEntry]:
    """解析用户段位配置文本:每行 "起始-结束 显示名"。"""
    out: list[RangeEntry] = []
    for line in text.split("\n"):
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        e = parse_range(line)
        if e is not None:
            out.append(e)
    out.sort(key=lambda r: r.lo)
    return out


def parse_range(line: str) -> RangeEntry | None:
    """解析一行 "1-100 新手"。"""
    fields = line.split()
    if len(fields) < 2:
        return None
    bounds = fields[0].split("-", 1)
    if len(bounds) != 2:
        return None
    try:
        lo, hi = int(bounds[0]), int(bounds[1])
    except ValueError:
        return None
    if hi < lo:
        return None
    return RangeEntry(lo, hi, " ".join(fields[1:]))


def parse_race(line: str) -> tuple[int, str, bool]:
    """解析 "3=火" 形式的种族/元素映射行。"""
    id_s, sep, name = line.strip().partition("=")
    if not sep:
        return 0, "", False
    try:
        v = int(id_s.strip())
    except ValueError:
        return 0, "", False
    return v, name.strip(), True


_SEP_CHARS = "/、,,;;|+"


def split_list(s: str) -> list[str]:
    """通用分隔切分。"""
    out: list[str] = []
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


def parse_level_skills(text: str) -> dict[int, list[str]]:
    """解析 "30=技能A,技能B" 形式的等级技能表。"""
    out: dict[int, list[str]] = {}
    for line in text.split("\n"):
        line = line.strip()
        if not line:
            continue
        lv, sep, skills = line.partition("=")
        if not sep:
            continue
        try:
            v = int(lv.strip())
        except ValueError:
            continue
        out[v] = split_list(skills)
    return out


def parse_blood_skills(text: str) -> list[str]:
    """解析血脉技能配置(每行一个技能名)。"""
    out: list[str] = []
    for line in text.split("\n"):
        line = line.strip()
        if line and not line.startswith("#"):
            out.append(line)
    return out


def lookup_range(ranges: list[RangeEntry], species: int) -> str:
    """按种族号查段位名。"""
    return lookup_range_by_size(ranges, species)


def lookup_range_by_size(ranges: list[RangeEntry], v: int) -> str:
    """按数值(血量/资质/种族号)查段位名。"""
    for r in ranges:
        if r.lo <= v <= r.hi:
            return r.name
    return ""


def lookup_row(name: str, level: int, ranges: list[RangeEntry]) -> str:
    """组装一只精灵的段位/信息行。"""
    rn = lookup_range_by_size(ranges, level)
    return f"{name} {rn}" if rn else name
