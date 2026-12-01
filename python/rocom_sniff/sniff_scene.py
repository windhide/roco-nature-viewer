"""sniff.scene: 场景事件流:PlayActs 拆包、出生(spawn)事件、单位名称补全。"""
from __future__ import annotations

from dataclasses import dataclass

from . import opname, pbwire, petnames
from .sniff_battle import Unit


@dataclass
class SceneEvent:
    """一条场景行为事件。"""
    kind: int = 0
    uid: int = 0
    arg: int = 0
    text: str = ""


def scene_acts(body: bytes) -> list[SceneEvent]:
    """把 PlayActs(含 BATCH)拆成扁平事件列表。"""
    m = pbwire.decode(body)
    out: list[SceneEvent] = []

    def walk(mm: pbwire.Msg) -> None:
        for f in mm.fields:
            if f.msg is not None:
                ev = scene_actor(f.msg)
                if ev is not None:
                    out.append(ev)
                walk(f.msg)

    walk(m)
    return out


def scene_actor(m: pbwire.Msg) -> SceneEvent | None:
    """把一条事件消息解析为 SceneEvent。"""
    ev = SceneEvent()
    ints = 0
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT:
            ints += 1
            if f.num == 1:
                ev.kind = f.var
            elif f.num == 2:
                ev.uid = f.var
            elif f.num == 3:
                ev.arg = f.var
        elif f.kind == pbwire.Kind.TEXT:
            if not ev.text:
                ev.text = f.text
    if ints < 2:
        return None
    return ev


def spawn_of(ev: SceneEvent) -> tuple[int, int, bool]:
    """判断事件是否"精灵出生/出现"并取其种族号。"""
    if ev.uid == 0 or ev.arg == 0:
        return 0, 0, False
    return ev.uid, ev.arg, True


def fill_unit_names(units: list[Unit], events: list[SceneEvent]) -> None:
    """用场景事件与已知数据补全单位名称。"""
    by_uid: dict[int, int] = {}
    for ev in events:
        uid, sp, ok = spawn_of(ev)
        if ok:
            by_uid[uid] = sp
    for u in units:
        if u.species == 0:
            u.species = by_uid.get(u.uid, 0)
        if not u.name or u.name == u.real_name:
            u.real_name = debug_pet_name(u.species)


def debug_pet_name(species: int) -> str:
    """种族号→显示名(轻量表优先)。"""
    if species == 0:
        return ""
    return petnames.Table.get(species, "")


def op_known(op: int) -> str:
    """sniff 关心的操作码名称(调试/日志用)。"""
    return opname.lookup(op)
