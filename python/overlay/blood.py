"""blood: 血脉技能集合与血量百分比工具。

blood_skill_set 来自原程序 main.map.init.1 的真实数据。
"""
from __future__ import annotations


# 已知血脉技能名集合(用于战斗/事件行标注)。
BLOOD_SKILL_SET = {n: True for n in (
    "晒太阳", "先发制人", "倾泻", "焚烧烙印",
    "有效预防", "风隐", "吓退", "欺诈契约",
)}


def pct_of(hp: int, max_hp: int) -> int:
    """血量百分比(0-100,容错)。"""
    if max_hp <= 0:
        return 0
    p = int(hp * 100 / max_hp)
    return max(0, min(100, p))


def blood_icon_index(pct: int) -> int:
    """血量百分比 → 血条图标序号(1..24)。"""
    if pct <= 0:
        return 1
    idx = pct // 4 + 1  # 每 4% 一档,共 25 档取前 24
    return min(idx, 24)


def trim_num(v: int) -> str:
    """数字截尾显示(大数缩写)。"""
    if v >= 100_000_000:
        return f"{v / 100_000_000:.1f}亿"
    if v >= 10_000:
        return f"{v / 10_000:.1f}万"
    return str(v)
