"""capture: TCP 重组 → GCP 分帧 → 密钥提取 → 0x4013 解密 → 应用层消息。

等价 Go 侧 rocom-parse/capture.Engine:实时源与离线 pcap 共用同一个处理循环。
TCP 重组采用简化实现(按流缓存乱序段,间隙超时后重同步,依赖 gcp.deframe 的
magic 重同步兜底)。
"""
from __future__ import annotations

import logging
import queue
import threading
import time
from dataclasses import dataclass, field
from typing import Callable, Iterable, Optional

from . import gcp

log = logging.getLogger("rocom_sniff.capture")

FLUSH_EVERY = 200          # 每处理这么多包尝试一次间隙清理
GAP_LAG = 1.0              # 乱序段滞留超过此时长(秒)即放弃等待并重同步
CLOSE_IDLE = 120.0         # 流空闲超过此时长(秒)即回收缓冲


@dataclass
class Message:
    """一条解密后的应用层消息。"""
    time: float = 0.0          # unix 秒(抓包时钟)
    direction: int = gcp.S2C
    opcode: int = 0
    session: str = ""          # "server:port|client:port"
    plain: bytes = b""         # 解密后完整明文(含 internal header)
    app_body: bytes = b""      # 剥离 internal header 后的 protobuf body


class KeyStore:
    """会话密钥持久化接口(由上层实现;engine.keys 为 None 时纯内存)。"""

    def load_key(self, conn_id: str) -> Optional[bytes]:
        return None

    def save_key(self, conn_id: str, key: bytes) -> None:
        pass


class _Session:
    """一个 GCP 连接,持有会话 AES 密钥(双向共享)。"""

    def __init__(self) -> None:
        self.lock = threading.Lock()
        self.key: Optional[bytes] = None
        self.from_cache = False  # key 来自持久化缓存,正确性待首个 s2c 校验确认
        self.confirmed = False

    def set_key(self, k: bytes) -> None:
        """记录 ACK 新协商的密钥:权威且即时生效,清除缓存态。"""
        with self.lock:
            self.key, self.from_cache, self.confirmed = k, False, False

    def get_key(self) -> Optional[bytes]:
        with self.lock:
            return self.key

    def load_cached_key(self, k: bytes) -> None:
        with self.lock:
            self.key, self.from_cache, self.confirmed = k, True, False

    def clear_key(self) -> None:
        with self.lock:
            self.key, self.from_cache, self.confirmed = None, False, False

    def cache_state(self) -> tuple[bool, bool]:
        with self.lock:
            return self.from_cache, self.confirmed

    def mark_confirmed(self) -> None:
        with self.lock:
            self.confirmed = True


class _FlowBuffer:
    """单向 TCP 流的有序重组缓冲。"""

    def __init__(self) -> None:
        self.next_seq: Optional[int] = None
        self.pending: dict[int, bytes] = {}  # seq → 越序段
        self.first_pending_ts = 0.0
        self.last_seen = 0.0

    def feed(self, seq: int, payload: bytes, ts: float) -> bytearray:
        """喂入一段数据,返回本轮新增的有序字节(调用方取走后清空)。"""
        self.last_seen = ts
        out = bytearray()
        if not payload:
            return out
        if self.next_seq is None:
            self.next_seq = seq
        if seq == self.next_seq:
            out += payload
            self.next_seq = (self.next_seq + len(payload)) & 0xFFFFFFFF
            while True:
                nxt = self.pending.pop(self.next_seq, None)
                if nxt is None:
                    break
                out += nxt
                self.next_seq = (self.next_seq + len(nxt)) & 0xFFFFFFFF
            return out
        if _seq_gt(seq, self.next_seq):
            # 越序:存进 pending 等缺失分段
            if self.pending:
                self.pending[seq] = payload
            else:
                self.pending[seq] = payload
                self.first_pending_ts = ts
            return out
        # 重传/重叠:切掉已见前缀
        offset = (self.next_seq - seq) & 0xFFFFFFFF
        if offset < len(payload):
            tail = payload[offset:]
            out += tail
            self.next_seq = (self.next_seq + len(tail)) & 0xFFFFFFFF
            while True:
                nxt = self.pending.pop(self.next_seq, None)
                if nxt is None:
                    break
                out += nxt
                self.next_seq = (self.next_seq + len(nxt)) & 0xFFFFFFFF
        return out

    def should_reset(self, now: float) -> bool:
        """间隙滞留过久或流已闲置:放弃缓冲,下次从新段重新对齐。"""
        if self.pending and self.first_pending_ts and \
                now - self.first_pending_ts > GAP_LAG:
            return True
        if self.last_seen and now - self.last_seen > CLOSE_IDLE:
            self.pending.clear()
            self.first_pending_ts = 0.0
            self.next_seq = None
            self.last_seen = 0.0
        return False

    def reset(self) -> None:
        self.pending.clear()
        self.first_pending_ts = 0.0
        self.next_seq = None


def _seq_gt(a: int, b: int) -> bool:
    """TCP 序号模 2^32 比较:a 在 b 之后。"""
    return ((a - b) & 0xFFFFFFFF) < 0x80000000


class Engine:
    """抓包解析引擎。"""

    def __init__(self, port: int) -> None:
        self.port = port
        self.out: "queue.Queue[Message]" = queue.Queue(maxsize=4096)
        self.keys: Optional[KeyStore] = None

        self._mu = threading.Lock()
        self._sessions: dict[str, _Session] = {}
        self._flows: dict[tuple, _FlowBuffer] = {}
        self._leftover: dict[tuple, bytearray] = {}  # flow → 未成帧的半包
        self.no_key = 0
        self.bad_key = 0
        self.skip_ips: set[str] = set()
        self._count = 0

    # -- 统计 --

    def add_skip_ip(self, ip: str) -> None:
        """登记一个需忽略的 IP(SNAT 副本去重)。"""
        self.skip_ips.add(ip)

    def no_key_dropped(self) -> int:
        with self._mu:
            return self.no_key

    def bad_key_dropped(self) -> int:
        with self._mu:
            return self.bad_key

    def _inc_no_key(self) -> None:
        with self._mu:
            self.no_key += 1

    def _inc_bad_key(self) -> None:
        with self._mu:
            self.bad_key += 1

    def _get_session(self, conn_id: str) -> _Session:
        with self._mu:
            s = self._sessions.get(conn_id)
            if s is None:
                s = _Session()
                if self.keys is not None:
                    k = self.keys.load_key(conn_id)
                    if k:
                        s.load_cached_key(k)
                        log.info("从缓存恢复会话密钥 [%s]", conn_id)
                self._sessions[conn_id] = s
            return s

    # -- 包处理 --

    def process(self, src: Iterable) -> None:
        """处理循环:消费 scapy 包直到耗尽。不关闭 out(实时源可能重启)。"""
        for pkt in src:
            self.feed_packet(pkt)

    def feed_packet(self, pkt) -> None:
        """喂入单个 scapy 包。"""
        from scapy.layers.inet import IP, TCP
        from scapy.layers.inet6 import IPv6

        tcp = pkt.getlayer(TCP)
        if tcp is None:
            return
        net = pkt.getlayer(IP) or pkt.getlayer(IPv6)
        if net is None:
            return
        sport, dport = int(tcp.sport), int(tcp.dport)
        if sport != self.port and dport != self.port:
            return
        src_ip = _ip_str(net, "src")
        dst_ip = _ip_str(net, "dst")
        if src_ip in self.skip_ips or dst_ip in self.skip_ips:
            return
        payload = bytes(tcp.payload)
        ts = float(pkt.time) if getattr(pkt, "time", None) else time.time()
        # 方向:目的端口是游戏端口 → c2s;源端口是游戏端口 → s2c
        if dport == self.port:
            direction = gcp.C2S
            server = f"{dst_ip}:{dport}"
            client = f"{src_ip}:{sport}"
        else:
            direction = gcp.S2C
            server = f"{src_ip}:{sport}"
            client = f"{dst_ip}:{dport}"
        conn_id = f"{server}|{client}"
        flow_key = (src_ip, sport, dst_ip, dport)
        self._handle_segment(conn_id, flow_key, direction, int(tcp.seq), payload, ts)

    def _handle_segment(self, conn_id: str, flow_key: tuple, direction: int,
                        seq: int, payload: bytes, ts: float) -> None:
        with self._mu:
            buf = self._flows.get(flow_key)
            if buf is None:
                buf = _FlowBuffer()
                self._flows[flow_key] = buf
                log.info("检测到新连接: 客户端 %s → 服务器 %s",
                         conn_id.split("|")[1], conn_id.split("|")[0])
            if buf.should_reset(ts):
                buf.reset()
                self._leftover.pop(flow_key, None)
            data = buf.feed(seq, payload, ts)
            self._count += 1
            if self._count % FLUSH_EVERY == 0:
                for fb in self._flows.values():
                    if fb.should_reset(ts):
                        fb.reset()
            acc = self._leftover.setdefault(flow_key, bytearray())
            acc += data
            pkts, rest = gcp.deframe(bytes(acc))
            del acc[:]
            if rest:
                acc.extend(rest)
        for p in pkts:
            self._on_gcp(conn_id, direction, p, ts)

    def _on_gcp(self, conn_id: str, direction: int, p: gcp.Packet, ts: float) -> None:
        sess = self._get_session(conn_id)
        if p.command == gcp.CMD_ACK:
            k = gcp.extract_key(p.header_extra)
            if k is not None:
                if sess.get_key() is None:
                    log.info("会话密钥就绪 [%s]", conn_id)
                sess.set_key(k)
                if self.keys is not None:
                    self.keys.save_key(conn_id, k)
        elif p.command == gcp.CMD_DATA:
            key = sess.get_key()
            if key is None:
                self._inc_no_key()
                return
            plain = gcp.decrypt_data(key, p.body)
            if plain is None:
                return
            # 校验明文结构:密钥错误时解出乱码,s2c 标记 0x55aa 恒定。
            if not gcp.valid_plain(direction, plain):
                self._inc_bad_key()
                from_cache, _cf = sess.cache_state()
                if from_cache:
                    log.warning("缓存密钥校验失败,已清除 [%s]", conn_id)
                    sess.clear_key()
                return
            from_cache, confirmed = sess.cache_state()
            if from_cache and not confirmed and direction == gcp.S2C:
                sess.mark_confirmed()
                log.info("缓存密钥已确认有效 [%s]", conn_id)
            op = gcp.app_opcode(direction, plain)
            if op is None:
                return
            body = gcp.app_body(direction, plain)
            msg = Message(
                time=ts,
                direction=direction,
                opcode=op,
                session=conn_id,
                plain=plain,
                app_body=body if body is not None else b"",
            )
            try:
                self.out.put_nowait(msg)
            except queue.Full:
                pass


def _ip_str(net_layer, attr: str) -> str:
    v = getattr(net_layer, attr, "")
    return str(v)
