"""home: 维护场景内玩家(Actor)状态:全量快照 + 增量 PlayActs 应用。"""
from __future__ import annotations

import struct
import time
from dataclasses import dataclass, field

from . import pbwire


@dataclass
class Actor:
    """场景里一个可见玩家/精灵。"""
    uid: int = 0
    name: str = ""
    species: int = 0  # 变身/跟随精灵的种族号(0=未带)
    level: int = 0
    x: float = 0.0
    y: float = 0.0
    shiny: bool = False
    seen: float = 0.0  # unix 秒

    def key(self) -> str:
        return str(self.uid)


class State:
    """一个场景的玩家集合。"""

    def __init__(self) -> None:
        self.actors: dict[int, Actor] = {}
        self.my_uid: int = 0

    def set_my_uid(self, uid: int) -> None:
        """标记自己的 UID(排序时置顶)。"""
        self.my_uid = uid

    def apply_acts(self, body: bytes) -> None:
        """应用一次场景行为流(ZONE_SCENE_PLAY_ACTS_NOTIFY / BATCH)。"""
        m = pbwire.decode(body)
        for f in m.fields:
            if f.msg is None:
                continue
            a = _parse_actor_msg(f.msg)
            if a is None:
                continue
            old = self.actors.get(a.uid)
            if old is not None:
                if a.name:
                    old.name = a.name
                if a.species:
                    old.species = a.species
                if a.level:
                    old.level = a.level
                old.shiny = old.shiny or a.shiny
                old.seen = a.seen
            else:
                self.actors[a.uid] = a

    def view(self) -> "View":
        """生成当前快照。"""
        v = View(my_uid=self.my_uid, count=len(self.actors))
        for a in self.actors.values():
            v.actors.append(Actor(**a.__dict__))
        v.actors.sort(key=lambda a: (a.uid != self.my_uid, a.uid))
        return v


@dataclass
class View:
    """对外的场景视图。"""
    my_uid: int = 0
    actors: list[Actor] = field(default_factory=list)
    count: int = 0

    def empty(self) -> bool:
        return self.count == 0

    def name_of(self, uid: int) -> str:
        """按 UID 查名字。"""
        for a in self.actors:
            if a.uid == uid:
                return a.name
        return ""


def parse_snapshot(body: bytes) -> tuple[State, int]:
    """解析全量同步(ZONE_PLAYER_SYNC_NOTIFY),重建场景。"""
    s = State()
    m = pbwire.decode(body)
    for f in m.fields:
        if f.msg is None:
            continue
        a = _parse_actor_msg(f.msg)
        if a is not None:
            s.actors[a.uid] = a
    return s, s.my_uid


def _parse_actor_msg(m: pbwire.Msg) -> Actor | None:
    """从一条 actor 消息解析(字段号启发式)。"""
    a = Actor()
    floats: list[float] = []
    ints = 0
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT:
            ints += 1
            if f.num == 1:
                a.uid = f.var
            elif f.num == 2:
                a.species = f.var & 0xFFFFFFFF
            elif f.num == 3:
                a.level = f.var & 0xFFFFFFFF
            # 4, 5: 可能是坐标或血量,先存着
        elif f.kind == pbwire.Kind.FIXED64:
            floats.append(struct.unpack("<d", struct.pack("<Q", f.var))[0])
        elif f.kind == pbwire.Kind.FIXED32:
            floats.append(struct.unpack("<f", struct.pack("<I", f.var & 0xFFFFFFFF))[0])
        elif f.kind == pbwire.Kind.TEXT:
            if f.num == 6 and not a.name:
                a.name = f.text
    if len(floats) >= 2:
        a.x, a.y = floats[0], floats[1]
    if a.uid == 0 or ints == 0:
        return None
    a.seen = time.time()
    return a
