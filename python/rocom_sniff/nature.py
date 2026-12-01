"""nature: 精灵性格表与加减成效果。"""
from __future__ import annotations

from dataclasses import dataclass


@dataclass
class Nature:
    name: str
    pos: str = ""  # 加成项: atk/def/spa/spd/spe 或空
    neg: str = ""  # 减项

    def effect(self) -> str:
        """返回性格的加/减显示,如 "物攻+ 速度-"。"""
        parts: list[str] = []
        if self.pos:
            parts.append(_STAT_NAMES.get(self.pos, self.pos) + "+")
        if self.neg:
            parts.append(_STAT_NAMES.get(self.neg, self.neg) + "-")
        return " ".join(parts) if parts else "无加减"


_STAT_NAMES = {"atk": "物攻", "def": "物防", "spa": "魔攻", "spd": "魔抗", "spe": "速度"}

# 25 个标准性格(加/减项,无加减的性格五项留空)。
_TABLE: dict[str, Nature] = {
    n: Nature(n)
    for n in ("勤奋", "坦率", "认真", "浮躁", "害羞")
}
_TABLE.update({
    "怕寂寞": Nature("怕寂寞"),
    "勇敢": Nature("勇敢", "atk", "spe"),
    "固执": Nature("固执", "atk", "spa"),
    "顽皮": Nature("顽皮", "atk", "spd"),
    "大胆": Nature("大胆", "def", "atk"),
    "悠闲": Nature("悠闲", "def", "spe"),
    "淘气": Nature("淘气", "def", "spa"),
    "乐天": Nature("乐天", "def", "spd"),
    "谨慎": Nature("谨慎", "spd", "atk"),
    "温顺": Nature("温顺", "spd", "def"),
    "慎重": Nature("慎重", "spd", "spa"),
    "自大": Nature("自大", "spd", "spe"),
    "胆小": Nature("胆小", "spe", "atk"),
    "急躁": Nature("急躁", "spe", "def"),
    "爽朗": Nature("爽朗", "spe", "spa"),
    "天真": Nature("天真", "spe", "spd"),
    "冷静": Nature("冷静", "spa", "atk"),
    "温和": Nature("温和", "spa", "def"),
    "马虎": Nature("马虎", "spa", "spd"),
    "稳重": Nature("稳重", "spa", "spe"),
})


def of(name: str) -> tuple[Nature, bool]:
    """按名称取性格;未知返回零值 + False。"""
    n = _TABLE.get(name)
    if n is None:
        return Nature(), False
    return n, True


def names() -> list[str]:
    """返回全部性格名。"""
    return list(_TABLE.keys())
