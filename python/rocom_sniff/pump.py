"""pump: 包源(scapy 实时嗅探 / pcap 文件回放)与设备选择。"""
from __future__ import annotations

import logging
from typing import Iterable

log = logging.getLogger("rocom_sniff.pump")

# 常见候选端口(8195 为主)。
CANDIDATE_PORTS = [8195, 8006, 8300, 1200, 1250, 1100, 1150, 1050, 1051, 8610, 8606]

_VIRTUAL_KEYWORDS = ("virtual", "vmware", "vbox", "loopback", "tap", "vpn",
                     "hyper-v", "vethernet", "npcap loopback")


def devices() -> list[dict]:
    """枚举 scapy 可用网卡(conf.ifaces),返回 [{name, desc, ipv4, virtual}]。"""
    from scapy.arch.windows import get_windows_if_list  # noqa: F401
    from scapy.config import conf

    out: list[dict] = []
    seen: set[str] = set()
    ifaces = getattr(conf, "ifaces", None)
    if ifaces is None:
        return out
    for dev in ifaces.values():
        name = getattr(dev, "network_name", None) or getattr(dev, "devname", "") or ""
        if not name or name in seen:
            continue
        seen.add(name)
        desc = getattr(dev, "description", "") or ""
        ipv4 = ""
        try:
            ips = getattr(dev, "ips", {})
            for ip in ips:
                if isinstance(ip, str) and "." in ip and not ip.endswith(".255"):
                    ipv4 = ip
                    break
        except Exception:
            pass
        out.append({"name": name, "desc": desc, "ipv4": ipv4,
                    "virtual": is_virtual(name, desc)})
    return out


def is_virtual(name: str, desc: str) -> bool:
    """虚拟网卡/回环判断(自动选择时跳过)。"""
    low = f"{name} {desc}".lower()
    return any(k in low for k in _VIRTUAL_KEYWORDS)


def auto_select() -> str | None:
    """自动选第一个非虚拟且有 IPv4 的设备。"""
    for d in devices():
        if not d["virtual"] and d["ipv4"]:
            return d["name"]
    return None


def live(device: str, port: int, filter_port: bool = True):
    """实时嗅探源:返回产出 scapy 包的迭代器。

    device 为 None 时用 conf.iface。BPF 过滤按端口收窄流量。
    """
    from scapy.sendrecv import sniff as _sniff

    bpf = f"tcp port {port}" if filter_port else None

    def gen() -> Iterable:
        while True:
            for pkt in _sniff(iface=device or None, filter=bpf,
                              store=False, stop_filter=_never, count=0):
                yield pkt

    return gen()


def _never(_pkt) -> bool:
    return False


def file(path: str):
    """离线 pcap 文件源。"""
    from scapy.utils import PcapReader

    def gen() -> Iterable:
        with PcapReader(path) as rd:
            for pkt in rd:
                yield pkt

    return gen()
