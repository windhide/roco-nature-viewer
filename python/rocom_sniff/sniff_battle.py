"""sniff.battle: 解析战斗消息(ZONE_BATTLE_FINISH_NOTIFY):参战方、队伍、单位列表。"""
from __future__ import annotations

from dataclasses import dataclass, field

from . import pbwire


@dataclass
class Unit:
    """战斗中一个参战单位(一只精灵)。"""
    uid: int = 0
    name: str = ""       # 服务端下发名
    real_name: str = ""  # 事件流里确认的真实种族名
    species: int = 0
    level: int = 0
    hp: int = 0
    max_hp: int = 0
    shiny: bool = False
    side: int = 0        # 0=我方 1=对方


@dataclass
class Battle:
    """一场战斗的完整视图。"""
    pvp: bool = False
    turn: int = 0
    units: list[Unit] = field(default_factory=list)
    teams: list[list[int]] = field(default_factory=lambda: [[], []])
    my_uid: int = 0
    enemy_uid: int = 0
    finished: bool = False


def parse_actor_uid(m: pbwire.Msg) -> int:
    """从战斗/场景消息中提取玩家 UID(启发式:字段 #1 的大整数)。"""
    v, ok = m.u64(1)
    if ok and v > 1000:
        return v
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT and f.var > (1 << 32):
            return f.var
    return 0


def battle_is_pvp(m: pbwire.Msg) -> bool:
    """判断战斗消息是否玩家对战。"""
    a, has_a = m.u64(5)
    b, has_b = m.u64(6)
    if has_a and has_b and a > 0 and b > 0:
        return True
    v, ok = m.u64(2)
    return ok and v == 1  # 备用类型字段


def battle_players(m: pbwire.Msg) -> list[int]:
    """提取参战玩家 UID 列表。"""
    out: list[int] = []
    for num in (5, 6):
        v, ok = m.u64(num)
        if ok and v > 0:
            out.append(v)
    return out


def battle_units(m: pbwire.Msg) -> list[Unit]:
    """提取全部参战单位。"""
    out: list[Unit] = []
    for num in (1, 2, 3, 4):
        for f in m.all(num):
            if f.msg is None:
                continue
            u = pet_unit_of(f.msg)
            if u is not None:
                out.append(u)
    return out


def pet_unit_of(m: pbwire.Msg) -> Unit | None:
    """把一条单位消息转成 Unit。"""
    u = Unit()
    ints = 0
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT:
            ints += 1
            if f.num == 1:
                u.uid = f.var
            elif f.num == 2:
                u.species = f.var & 0xFFFFFFFF
            elif f.num == 3:
                u.level = f.var & 0xFFFFFFFF
            elif f.num == 4:
                u.hp = f.var
            elif f.num == 5:
                u.max_hp = f.var
            elif f.num == 6 and f.var == 1:
                u.shiny = True
            elif f.num == 7 and f.var == 1:
                u.side = 1
        elif f.kind == pbwire.Kind.TEXT:
            if f.num == 8 and not u.name:
                u.name = f.text
    if u.uid == 0 or u.species == 0 or ints < 2:
        return None
    if u.max_hp == 0 and u.hp > 0:
        u.max_hp = u.hp
    return u


def battle_teams(units: list[Unit]) -> list[list[int]]:
    """把单位按阵营分组,返回两侧 UID 列表。"""
    t: list[list[int]] = [[], []]
    for u in units:
        (t[0] if u.side == 0 else t[1]).append(u.uid)
    return t


def battle_switch_units(m: pbwire.Msg) -> list[int]:
    """找出本回合换上的单位(带 switch 标记的子消息)。"""
    out: list[int] = []
    for f in m.all(9):
        if f.msg is None:
            continue
        uid = parse_actor_uid(f.msg)
        if uid:
            out.append(uid)
    return out
