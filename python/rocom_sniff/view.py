"""sniff.view: 对外快照:World 及各子视图(供 overlay 渲染)。"""
from __future__ import annotations

import time
from dataclasses import dataclass, field

from . import home
from .sniff_battle import Unit


@dataclass
class BattleView:
    """战斗的展示快照。"""
    pvp: bool = False
    turn: int = 0
    my_uid: int = 0
    enemy_uid: int = 0
    units: list[Unit] = field(default_factory=list)


@dataclass
class EggView:
    """一颗蛋的展示条目。"""
    config_id: int = 0
    name: str = ""
    count: int = 0
    slots: list[int] = field(default_factory=list)
    size: str = ""


@dataclass
class HatchView:
    """一个孵蛋位的展示条目。"""
    config_id: int = 0
    name: str = ""
    end_at: float = 0.0   # unix 秒(0=未知)
    done: bool = False
    remain: float = 0.0   # 剩余秒数


@dataclass
class AccountView:
    """账号的展示快照。"""
    uid: int = 0
    name: str = ""
    conn_id: str = ""
    updated: float = 0.0


@dataclass
class HomeInfo:
    """场景视图(带空场提示)。"""
    my_uid: int = 0
    count: int = 0
    actors: list[home.Actor] = field(default_factory=list)
    note: str = ""


@dataclass
class World:
    """Collector 的全量只读快照。"""
    accounts: list[AccountView] = field(default_factory=list)
    active: int = 0
    home: HomeInfo = field(default_factory=HomeInfo)
    eggs: list[EggView] = field(default_factory=list)
    hatches: list[HatchView] = field(default_factory=list)
    battle: BattleView | None = None
    recent: list = field(default_factory=list)
    stats: dict = field(default_factory=dict)
    notes: list[str] = field(default_factory=list)
    updated: float = 0.0


def egg_size_of(slots: list[int]) -> str:
    """由花纹槽数推断蛋规格显示。"""
    if not slots:
        return ""
    return f"{len(slots)}花纹"


def egg_hatch_of(config_id: int) -> float:
    """蛋的标准孵化时长(秒);特殊蛋由服务端 deadline 字段覆盖。"""
    return 8 * 3600


def standard_egg_name(species: int, lookup) -> str:
    """由种族名拼标准蛋名(lookup: 种族号→名)。"""
    n = lookup(species)
    if n:
        return n + "的蛋"
    return f"{species}号蛋"


def variant_egg(base: str) -> str:
    """异色/变异蛋名。"""
    return base + "(异色)"
