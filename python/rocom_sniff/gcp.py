"""gcp: 洛克王国 tsf4g/GCP 协议的分帧、密钥提取与 0x4013 解密。

协议布局(实测,多字节默认大端):
    HEAD.base 定长 21 字节:
      [0:2]   magic = 0x3366
      [2:4]   head_version  [4:6] body_version
      [6:8]   command (BE): 0x1001 SYN / 0x1002 ACK / 0x4013 DATA
      [8]     方向/flag     [9:13] sequence(BE u32)
      [13:17] hdr_len(BE u32)   [17:21] body_len(BE u32)
      整包长度 = hdr_len + body_len, body 从 hdr_len 偏移开始

密钥: 0x1002 ACK 的 header_extra[2:18] 是 16 字节 AES key(服务器明文下发)。
解密: 0x4013 body 用 AES-CBC, embedded_iv(body[:16]=IV) 或 fixed_iv。
"""
from __future__ import annotations

import struct
from dataclasses import dataclass

FIXED_HDR_LEN = 21
KEY_OFFSET = 2
KEY_LEN = 16

MAGIC = b"\x33\x66"
FIXED_AES_IV = b"\x00" * 16

S2C_BODY_OFFSET = 10
S2C_OPCODE_OFFSET = 2
C2S_OPCODE_OFFSET = 6
S2C_MARKER_OFFSET = 4
S2C_MARKER = b"\x55\xaa"

CMD_SYN = 0x1001
CMD_ACK = 0x1002
CMD_AUTH_REQ = 0x2001
CMD_AUTH_RSP = 0x2002
CMD_DATA = 0x4013
CMD_HEARTBEAT = 0x9001
CMD_SSTOP = 0x5002

C2S = 0  # 客户端 -> 服务器 (dst port 8195)
S2C = 1  # 服务器 -> 客户端


def direction_str(d: int) -> str:
    return "c2s" if d == C2S else "s2c"


@dataclass
class Packet:
    """一个完整的 GCP 协议包(已按 hdr_len+body_len 切分)。"""

    command: int
    sequence: int
    header_extra: bytes
    body: bytes


def valid_plain(direction: int, plain: bytes) -> bool:
    """s2c 明文 [4:6] 恒为 0x55aa,可校验密钥正确性;c2s 恒 True。"""
    if direction != S2C:
        return True
    return len(plain) >= S2C_MARKER_OFFSET + 2 and \
        plain[S2C_MARKER_OFFSET:S2C_MARKER_OFFSET + 2] == S2C_MARKER


def _index_magic(buf: bytes, start: int) -> int:
    i = buf.find(MAGIC, start)
    return i


def deframe(buf: bytes) -> tuple[list[Packet], bytes]:
    """从字节流缓冲切出尽可能多的完整 GCP 包,返回 (包列表, 剩余字节)。"""
    pkts: list[Packet] = []
    off = 0
    n = len(buf)
    while off + FIXED_HDR_LEN <= n:
        if buf[off:off + 2] != MAGIC:
            nxt = _index_magic(buf, off + 1)
            if nxt < 0:
                return pkts, b""
            off = nxt
            continue
        cmd, seq, hdr_len, body_len = struct.unpack_from(">HHI", buf, off + 6)[0], \
            struct.unpack_from(">I", buf, off + 9)[0], \
            struct.unpack_from(">I", buf, off + 13)[0], \
            struct.unpack_from(">I", buf, off + 17)[0]
        if hdr_len < FIXED_HDR_LEN or hdr_len + body_len > 8 * 1024 * 1024:
            off += 2  # 头部不合理,跳过当前 magic
            continue
        total = hdr_len + body_len
        if off + total > n:
            break  # 包不完整,等待更多数据
        pkts.append(Packet(
            command=cmd,
            sequence=seq,
            header_extra=buf[off + FIXED_HDR_LEN:off + hdr_len],
            body=buf[off + hdr_len:off + total],
        ))
        off += total
    return pkts, buf[off:]


def extract_key(ack_header_extra: bytes) -> bytes | None:
    """从 0x1002 ACK 的 header_extra 提取 16 字节 AES 会话密钥。"""
    if len(ack_header_extra) < KEY_OFFSET + KEY_LEN:
        return None
    return ack_header_extra[KEY_OFFSET:KEY_OFFSET + KEY_LEN]


def decrypt_data(key: bytes, body: bytes) -> bytes | None:
    """解密 0x4013 DATA body,自动尝试 embedded_iv 与 fixed_iv。"""
    from Crypto.Cipher import AES

    try:
        cipher = AES.new(key, AES.MODE_CBC, FIXED_AES_IV)
        if len(body) >= 32 and (len(body) - 16) % 16 == 0:
            # embedded_iv: body[:16]=IV, body[16:]=密文
            return AES.new(key, AES.MODE_CBC, body[:16]).decrypt(body[16:])
        if len(body) >= 16 and len(body) % 16 == 0:
            # fixed_iv: 整体即密文
            return cipher.decrypt(body)
        return None
    except ValueError:
        return None


def app_opcode(direction: int, plain: bytes) -> int | None:
    """从解密明文提取应用层 opcode(c2s 在偏移 6,s2c 在偏移 2)。"""
    off = C2S_OPCODE_OFFSET if direction == C2S else S2C_OPCODE_OFFSET
    if len(plain) < off + 2:
        return None
    return struct.unpack_from(">H", plain, off)[0]


def app_body(direction: int, plain: bytes) -> bytes | None:
    """剥离 internal header,返回应用层 protobuf body。"""
    if direction == S2C:
        return plain[S2C_BODY_OFFSET:] if len(plain) >= S2C_BODY_OFFSET else None
    return plain[8:] if len(plain) >= 8 else None
