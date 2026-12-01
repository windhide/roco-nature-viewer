"""petcard: 解析精灵卡片数据(ZONE_GET_PET_INFO_BY_PAGE_RSP / 单只精灵数据)。"""
from __future__ import annotations

from dataclasses import dataclass, field

from . import nature, pbwire


@dataclass
class Card:
    """一只精灵的解析结果。"""
    uid: int = 0          # 精灵实例 ID
    species: int = 0      # 种族号(图标编号)
    nick: str = ""        # 昵称(空则用种族名)
    level: int = 0
    exp: int = 0
    shiny: bool = False
    nature: str = ""      # 性格名
    talent: list[int] = field(default_factory=list)  # 资质(攻击/防御/魔攻/魔抗/速度)
    skills: list[int] = field(default_factory=list)  # 技能配置号
    config_id: int = 0    # 服务端内部配置引用

    def equal(self, o: "Card") -> bool:
        """比较两只精灵卡是否等价(用于增量刷新)。"""
        return (self.uid == o.uid and self.species == o.species and
                self.nick == o.nick and self.level == o.level and
                self.exp == o.exp and self.shiny == o.shiny and
                self.nature == o.nature and self.talent == o.talent and
                self.skills == o.skills)

    def nature_effect(self) -> str:
        """性格加减显示,如 "物攻+ 速度-"。"""
        n, ok = nature.of(self.nature)
        return n.effect() if ok else ""


def page_info(body: bytes) -> tuple[int, int]:
    """从分页响应取 (total_pages, page_index)。"""
    m = pbwire.decode(body)
    total, _ = m.u64(2)
    page, _ = m.u64(3)
    return total, page


def parse_page(body: bytes) -> list[Card]:
    """解析一页精灵列表。"""
    m = pbwire.decode(body)
    out: list[Card] = []
    for f in m.all(1):  # repeated PetInfo
        if f.msg is not None:
            c = _parse_pet_msg(f.msg)
            if c is not None:
                out.append(c)
    return out


def parse_pet_data(body: bytes) -> list[Card]:
    """解析单只精灵数据(升级/进化/获得等推送)。"""
    m = pbwire.decode(body)
    c = _parse_pet_msg(m)
    if c is not None:
        return [c]
    out: list[Card] = []
    for num in (1, 2, 3):
        for f in m.all(num):
            if f.msg is not None:
                c = _parse_pet_msg(f.msg)
                if c is not None:
                    out.append(c)
    return out


def _parse_pet_msg(m: pbwire.Msg) -> Card | None:
    """从一条 PetInfo 消息提取卡片。"""
    c = Card()
    ints = 0
    for f in m.fields:
        if f.kind == pbwire.Kind.VARINT:
            ints += 1
            if f.num == 1:
                c.uid = f.var
            elif f.num == 2:
                c.species = f.var & 0xFFFFFFFF
            elif f.num == 3:
                c.level = f.var & 0xFFFFFFFF
            elif f.num == 4:
                c.exp = f.var
            elif f.num == 5 and f.var == 1:
                c.shiny = True
        elif f.kind == pbwire.Kind.TEXT:
            if f.num == 6 and not c.nick:
                c.nick = f.text.strip()
    # 资质/技能:packed repeated
    for num in (7, 8):
        for f in m.all(num):
            if f.kind in (pbwire.Kind.BYTES, pbwire.Kind.TEXT):
                vs = pbwire.packed_varints(f.raw)
                if num == 7 and 0 < len(vs) <= 6:
                    c.talent = vs
                if num == 8 and vs:
                    c.skills = vs
    # 性格:可能是 varint 索引或文本
    if not c.nature:
        for num in (9, 10):
            v, ok = m.u64(num)
            if ok:
                names = nature.names()
                if v < len(names):
                    c.nature = names[v]
            else:
                b, ok = m.blob(num)
                if ok:
                    c.nature = b.decode("utf-8", "replace").strip()
    if c.uid == 0 or c.species == 0 or ints < 2:
        return None
    return c
