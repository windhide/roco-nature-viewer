"""pbwire: 无 schema 的 protobuf wire-format 通用解码器。

按启发式区分嵌套消息 / 文本 / packed varint,供上层按字段号探测游戏结构。
"""
from __future__ import annotations

import dataclasses
from typing import Callable, List, Optional, Tuple


class Kind:
    VARINT = 0
    FIXED64 = 1
    FIXED32 = 2
    BYTES = 3
    TEXT = 4

    _names = {0: "varint", 1: "fixed64", 2: "fixed32", 4: "text", 3: "bytes"}

    @classmethod
    def name(cls, k: int) -> str:
        return cls._names.get(k, "bytes")


@dataclasses.dataclass
class Field:
    num: int
    kind: int = Kind.BYTES
    var: int = 0        # VARINT / FIXED64 / FIXED32 值
    raw: bytes = b""    # BYTES / TEXT 原始内容
    msg: Optional["Msg"] = None  # BYTES 且子内容可解析为消息时非 None
    text: str = ""      # TEXT 时非空

    def is_blob(self) -> bool:
        return self.kind == Kind.BYTES and self.msg is None


class Msg:
    """一层消息的字段集合。"""

    def __init__(self, fields: Optional[List[Field]] = None):
        self.fields: List[Field] = fields or []

    def all(self, num: int) -> List[Field]:
        return [f for f in self.fields if f.num == num]

    def get(self, num: int) -> Optional[Field]:
        for f in self.fields:
            if f.num == num:
                return f
        return None

    def u64(self, num: int) -> Tuple[int, bool]:
        f = self.get(num)
        if f is None or f.kind != Kind.VARINT:
            return 0, False
        return f.var, True

    def i64(self, num: int) -> Tuple[int, bool]:
        v, ok = self.u64(num)
        return int(v), ok

    def blob(self, num: int) -> Tuple[bytes, bool]:
        f = self.get(num)
        if f is None or f.kind not in (Kind.BYTES, Kind.TEXT):
            return b"", False
        return f.raw, True

    def sub(self, num: int) -> Optional["Msg"]:
        f = self.get(num)
        if f is None:
            return None
        return f.msg

    def __str__(self) -> str:
        out: List[str] = []
        _dump(self, out, 0, 4)
        return "".join(out)


MAX_DEPTH = 12
MAX_FIELD_COUNT = 4096


def _uvarint(data: bytes, i: int) -> Tuple[int, int]:
    """从 data[i:] 读一个 Uvarint,返回 (值, 消耗字节数);失败返回 (0, 0)。"""
    result = 0
    shift = 0
    n = len(data)
    while i < n:
        b = data[i]
        i += 1
        result |= (b & 0x7F) << shift
        if b < 0x80:
            return result & 0xFFFFFFFFFFFFFFFF, i
        shift += 7
        if shift >= 64:
            return 0, 0
    return 0, 0


def decode(data: bytes) -> Msg:
    """解析一段 protobuf 消息;数据非法时字段尽量保留(已解析部分)。"""
    m, _ = _decode_at(data, 0)
    if m is None:
        return Msg()
    return m


def _decode_at(data: bytes, depth: int) -> Tuple[Optional[Msg], bool]:
    if depth > MAX_DEPTH:
        return None, False
    fields: List[Field] = []
    i = 0
    n = len(data)
    while i < n:
        key, ni = _uvarint(data, i)
        if ni <= 0:
            return None, False
        i = ni
        num = key >> 3
        wire = key & 7
        if num == 0 or num > (1 << 29):
            return None, False
        if wire == 0:  # varint
            v, ni = _uvarint(data, i)
            if ni <= 0:
                return None, False
            i = ni
            fields.append(Field(num=num, kind=Kind.VARINT, var=v))
        elif wire == 1:  # fixed64
            if i + 8 > n:
                return None, False
            fields.append(Field(num=num, kind=Kind.FIXED64,
                                var=int.from_bytes(data[i:i + 8], "little")))
            i += 8
        elif wire == 2:  # bytes
            l, ni = _uvarint(data, i)
            if ni <= 0 or ni + l > n:
                return None, False
            i = ni
            raw = data[i:i + l]
            i += l
            f = Field(num=num, kind=Kind.BYTES, raw=raw)
            if _is_text(raw):
                f.kind = Kind.TEXT
                f.text = raw.decode("utf-8", "replace")
            elif depth < MAX_DEPTH:
                sub, ok = _decode_at(raw, depth + 1)
                if ok and sub is not None and _quality(sub) * 4 >= len(raw):
                    f.msg = sub
            fields.append(f)
        elif wire == 5:  # fixed32
            if i + 4 > n:
                return None, False
            fields.append(Field(num=num, kind=Kind.FIXED32,
                                var=int.from_bytes(data[i:i + 4], "little")))
            i += 4
        else:
            return None, False
        if len(fields) > MAX_FIELD_COUNT:
            return None, False
    return Msg(fields), True


def _quality(m: Optional[Msg]) -> int:
    """评价一个 Msg 解码结果的"可信度"(字段数占比等)。"""
    if m is None:
        return 0
    q = 0
    for f in m.fields:
        if f.kind == Kind.VARINT:
            q += 2
        elif f.kind in (Kind.FIXED32, Kind.FIXED64):
            q += 1
        elif f.kind == Kind.TEXT:
            q += 2
        elif f.kind == Kind.BYTES:
            q += _quality(f.msg) if f.msg is not None else 1
    return q


def _is_text(b: bytes) -> bool:
    """判断字节串是否更像 UTF-8 文本(可打印占比高)。"""
    if not b:
        return False
    try:
        s = b.decode("utf-8")
    except UnicodeDecodeError:
        return False
    score = 0
    for r in s:
        if 0x20 <= ord(r) < 0x7F or r in "\n\t":
            score += 2
        elif 0x4E00 <= ord(r) <= 0x9FFF or 0x3040 <= ord(r) <= 0x30FF:
            score += 2
        elif ord(r) >= 0x80:
            score += 1
        else:
            score -= 2
    return score * 2 > len(b) * 2


def is_msg(b: bytes) -> bool:
    """判断字节串能否作为一条 protobuf 消息完整解析。"""
    if not b or _is_text(b):
        return False
    _, ok = _decode_at(b, 1)
    return ok


def scan(m: Msg, fn: Callable[[List[int], Field], None]) -> None:
    """递归遍历消息树,对每个字段调用 fn(path, field)。"""

    def walk(cur: Msg, path: List[int]) -> None:
        for f in cur.fields:
            fn(path, f)
            if f.msg is not None:
                walk(f.msg, path + [f.num])

    walk(m, [])


def packed_varints(raw: bytes) -> List[int]:
    """解析 packed repeated varint 的原始字节。"""
    out: List[int] = []
    i = 0
    while i < len(raw):
        v, n = _uvarint(raw, i)
        if n <= 0:
            return out
        i = n
        out.append(v)
    return out


def hex_limit(b: bytes, limit: int) -> str:
    if len(b) > limit:
        return f"{b[:limit].hex()}…({len(b)} bytes)"
    return b.hex()


def _dump(m: Msg, out: List[str], depth: int, max_depth: int) -> None:
    pad = "  " * depth
    for f in m.fields:
        out.append(f"{pad}#{f.num}({Kind.name(f.kind)}) ")
        if f.kind == Kind.VARINT:
            out.append(f"{f.var}\n")
        elif f.kind == Kind.FIXED64:
            out.append(f"0x{f.var:016x}\n")
        elif f.kind == Kind.FIXED32:
            out.append(f"0x{f.var:08x}\n")
        elif f.kind == Kind.TEXT:
            out.append(f"{f.text!r}\n")
        else:
            if f.msg is not None and depth < max_depth:
                out.append("{\n")
                _dump(f.msg, out, depth + 1, max_depth)
                out.append(pad + "}\n")
            else:
                out.append(hex_limit(f.raw, 24) + "\n")
