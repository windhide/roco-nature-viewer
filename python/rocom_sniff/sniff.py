"""sniff: 组合 capture 引擎与各解析器,维护按账号划分的世界状态。

产出 World 快照供 UI 消费;并实现 capture.KeyStore 以持久化会话密钥。
"""
from __future__ import annotations

import logging
import threading
import time
from dataclasses import dataclass, field

from . import bag, capture, home, opname, petcard, petinfo, petnames, pbwire, vault
from . import sniff_battle as battle
from . import sniff_scene as scene
from . import view
from .view import BattleView

log = logging.getLogger("rocom_sniff.sniff")

Msg = capture.Message

RECENT_CAP = 64


class Hub:
    """刷新广播器:broadcast 唤醒所有订阅的 UI。"""

    def __init__(self) -> None:
        self._mu = threading.Lock()
        self._subs: list["queue_lite"] = []

    def subscribe(self) -> "queue_lite":
        ch = queue_lite()
        with self._mu:
            self._subs.append(ch)
        return ch

    def broadcast(self) -> None:
        """通知全部订阅者(非阻塞,合并重复)。"""
        with self._mu:
            for ch in self._subs:
                ch.notify()


class queue_lite:
    """容量 1 的信号灯(重复通知合并)。"""

    def __init__(self) -> None:
        import queue as _q
        self._q: "_q.Queue[None]" = _q.Queue(maxsize=1)

    def notify(self) -> None:
        try:
            self._q.put_nowait(None)
        except Exception:
            pass

    def wait(self, timeout: float | None = None) -> bool:
        try:
            self._q.get(timeout=timeout)
            return True
        except Exception:
            return False

    def poll(self) -> bool:
        try:
            self._q.get_nowait()
            return True
        except Exception:
            return False


@dataclass
class Account:
    """一个已登录账号的完整状态。"""
    uid: int = 0
    name: str = ""
    conn_id: str = ""
    home_state: home.State = field(default_factory=home.State)
    eggs: dict = field(default_factory=dict)      # key → bag.Egg
    hatches: dict = field(default_factory=dict)   # key → bag.Hatch
    battle: battle.Battle | None = None
    updated: float = 0.0


def _acc_key(uid: int) -> str:
    return f"uid:{uid}"


class Collector:
    """聚合多引擎消息流,维护世界状态。"""

    def __init__(self, db: petinfo.DB | None = None,
                 store: vault.Vault | None = None) -> None:
        self.mu = threading.RLock()
        self.db = db
        self.store = store
        self.hub = Hub()
        self.engines: list[capture.Engine] = []

        self.accounts: dict[str, Account] = {}   # key = uid:N
        self.conn_account: dict[str, str] = {}   # connID → account key
        self.active_uid: int = 0
        self.active_key: str = ""

        self.stats: dict[str, int] = {}
        self.recent: list[Msg] = []
        self.keys: dict[str, bytes] = {}
        self.rounds: dict[str, bag.Round] = {}   # connID → 背包分页聚合

    # -- 引擎挂接 --

    def hub_(self) -> Hub:
        return self.hub

    def add_engine(self, e: capture.Engine) -> None:
        """挂接一个 capture 引擎,后台线程消费其消息流。"""
        with self.mu:
            self.engines.append(e)
        e.keys = self
        t = threading.Thread(target=self._consume, args=(e,), daemon=True)
        t.start()

    def _consume(self, e: capture.Engine) -> None:
        while True:
            try:
                m = e.out.get(timeout=1.0)
            except Exception:
                continue
            self.add(m)
            self.hub.broadcast()

    # -- 消息处理 --

    def add(self, m: Msg) -> None:
        """处理一条消息:归属账号、按 opcode 分发。"""
        with self.mu:
            self._bump_stat("msg")
            self._account_of(m)
            self.recent.append(m)
            if len(self.recent) > RECENT_CAP:
                self.recent = self.recent[-RECENT_CAP:]

        if m.opcode == opname.OpZoneLoginRsp:
            self._collect_account(m)
        elif m.opcode == opname.OpZoneGetPetInfoByPageRsp:
            self._ingest_pets(m)
        elif m.opcode == opname.OpZoneGetBagItemInfoByPageRsp:
            self._ingest_bag(m)
        elif m.opcode in (opname.OpZoneGetAllHatchStatusRsp, opname.OpZoneCrackEggRsp,
                          opname.OpZoneStopHatchRsp, opname.OpZoneSceneEndThrowRsp):
            self._ingest_hatch(m)
        elif m.opcode == opname.OpZonePlayerSyncNotify:
            if m.app_body:
                st, uid = home.parse_snapshot(m.app_body)
                with self.mu:
                    acc = self._active_account_locked()
                    if acc is not None:
                        acc.home_state = st
                        if uid:
                            acc.home_state.my_uid = uid
                            self.active_uid = uid
                        acc.updated = time.time()
        elif m.opcode in (opname.OpZoneScenePlayActsNotify,
                          opname.OpZoneScenePlayActsBatchNotify):
            if m.app_body:
                with self.mu:
                    acc = self._active_account_locked()
                    if acc is not None:
                        acc.home_state.apply_acts(m.app_body)
                        acc.updated = time.time()
        elif m.opcode == opname.OpZoneBattleFinishNotify:
            self._ingest_battle(m)
        self._save_vault_dirty()

    def _account_of(self, m: Msg) -> Account | None:
        """归属消息到账号(按会话;未知会话挂到活跃账号)。"""
        key = self.conn_account.get(m.session)
        if key is not None:
            return self.accounts.get(key)
        acc = self._active_account_locked()
        if acc is not None:
            self.conn_account[m.session] = _acc_key(acc.uid)
            acc.conn_id = m.session
        return acc

    def _active_account_locked(self) -> Account:
        """返回活跃账号(无则 lazily 创建)。"""
        if self.active_key:
            return self.accounts[self.active_key]
        acc = Account(updated=time.time())
        self.active_key = _acc_key(acc.uid)
        self.accounts[self.active_key] = acc
        return acc

    def _collect_account(self, m: Msg) -> None:
        """解析登录响应,建立/绑定账号。"""
        uid, name = _parse_login(m.app_body)
        with self.mu:
            if uid == 0:
                return
            key = _acc_key(uid)
            acc = self.accounts.get(key)
            if acc is None:
                acc = Account()
                self.accounts[key] = acc
            acc.uid = uid
            if name:
                acc.name = name
            acc.conn_id = m.session
            acc.updated = time.time()
            self.conn_account[m.session] = key
            self.active_uid = uid
            self.active_key = key
            self._bump_stat("login")
            if self.store is not None:
                self.store.touch(str(uid), name)

    def uid(self) -> int:
        with self.mu:
            return self.active_uid

    def self_actor(self) -> home.Actor | None:
        """当前账号在场景中的 Actor。"""
        with self.mu:
            acc = self._active_account_locked()
            if acc is None:
                return None
            v = acc.home_state.view()
            for a in v.actors:
                if a.uid == v.my_uid:
                    return a
        return None

    # -- 各类 ingest --

    def _ingest_pets(self, m: Msg) -> None:
        cards = petcard.parse_page(m.app_body)
        if not cards:
            return
        with self.mu:
            acc = self._active_account_locked()
            if acc is None:
                return
            self._bump_stat("pets")
            acc.updated = time.time()

    def _ingest_bag(self, m: Msg) -> None:
        eggs = bag.parse_page(m.app_body)
        if not eggs:
            return
        total, page = bag.page_info(m.app_body)
        with self.mu:
            rd = self.rounds.get(m.session)
            if rd is None:
                rd = bag.Round(total)
                self.rounds[m.session] = rd
            rd.add_page(page, eggs)
            if not rd.complete():
                return
            all_eggs = rd.collect()
            del self.rounds[m.session]
            acc = self._active_account_locked()
            if acc is None:
                return
            self._merge_eggs(acc, all_eggs)
            self._bump_stat("bag")
            acc.updated = time.time()

    def _ingest_hatch(self, m: Msg) -> None:
        eggs = bag.parse_hatches(m.app_body)
        if not eggs:
            return
        with self.mu:
            acc = self._active_account_locked()
            if acc is None:
                return
            self._merge_hatches(acc, eggs)
            self._update_hatch_deadlines(m.app_body, acc)
            self._bump_stat("hatch")
            acc.updated = time.time()

    def _merge_eggs(self, acc: Account, eggs: list[bag.Egg]) -> None:
        for e in eggs:
            acc.eggs[e.key()] = e
            self._fill_egg_by_config_id(e)

    def _merge_hatches(self, acc: Account, eggs: list[bag.Egg]) -> None:
        for e in eggs:
            h = acc.hatches.get(e.key())
            if h is None:
                h = bag.Hatch(egg=e)
                acc.hatches[e.key()] = h
            h.egg = e
            self._fill_egg_by_config_id(e)

    def _update_hatch_deadlines(self, body: bytes, acc: Account) -> None:
        """从孵蛋消息提取截止时间字段。"""
        m = pbwire.decode(body)
        sec, ok = m.u64(4)
        if not ok or sec == 0:
            return
        end = float(sec)
        now = time.time()
        for h in acc.hatches.values():
            if h.end_at == 0 or h.end_at < now:
                h.end_at = end

    def _fill_egg_by_config_id(self, e: bag.Egg) -> None:
        """用图鉴/轻量表补蛋名。"""
        self._fill_egg_by_egg_data_id(e)
        if e.config_id > 0:
            eg = self.db.egg_of(e.config_id) if self.db is not None else None
            if eg is not None:
                if not e.name:
                    e.name = eg.name
                return
            if not e.name:
                n = petnames.Eggs.get(e.config_id)
                if n:
                    e.name = n

    def _fill_egg_by_egg_data_id(self, e: bag.Egg) -> None:
        """由蛋数据(槽位/组别)推断名称。"""
        if e.name:
            return
        if e.slots:
            e.name = view.standard_egg_name(e.slots[0], self._pet_name)

    def _pet_name(self, species: int) -> str:
        return petnames.Table.get(species, "")

    def resolve_egg_name(self, e: bag.Egg) -> str:
        """展示名。"""
        if e.name:
            return e.name
        return f"蛋#{e.config_id}"

    # -- KeyStore --

    def save_key(self, conn_id: str, key: bytes) -> None:
        """实现 capture.KeyStore:落盘会话密钥。"""
        with self.mu:
            self.keys[conn_id] = bytes(key)
            self._bump_stat("keys")

    def load_key(self, conn_id: str) -> bytes | None:
        """实现 capture.KeyStore:恢复会话密钥。"""
        with self.mu:
            return self.keys.get(conn_id)

    # -- 世界快照 --

    def world_view(self) -> view.World:
        """生成当前世界快照(浅拷贝,调用方可安全读取)。"""
        with self.mu:
            w = view.World(active=self.active_uid, updated=time.time())
            w.stats = dict(self.stats)
            acc = self._active_account_locked()
            if acc is None:
                w.notes.append(self._home_empty_note())
                w.recent = self._recent_msgs(8)
                return w
            w.home = self._home_view(acc)
            w.eggs = self._eggs_view(acc)
            w.hatches = self._hatches_view(acc)
            if acc.battle is not None and not acc.battle.finished:
                b = acc.battle
                w.battle = BattleView(
                    pvp=b.pvp, turn=b.turn, my_uid=b.my_uid, enemy_uid=b.enemy_uid,
                    units=list(b.units))
            for a in self.accounts.values():
                w.accounts.append(view.AccountView(
                    uid=a.uid, name=a.name, conn_id=a.conn_id, updated=a.updated))
            w.accounts.sort(key=lambda a: a.uid)
            w.recent = self._recent_msgs(8)
            return w

    def _home_view(self, acc: Account) -> view.HomeInfo:
        v = acc.home_state.view()
        hv = view.HomeInfo(my_uid=v.my_uid, count=v.count, actors=v.actors)
        if v.empty():
            hv.note = self._home_empty_note()
        return hv

    def _eggs_view(self, acc: Account) -> list[view.EggView]:
        out: list[view.EggView] = []
        for e in acc.eggs.values():
            out.append(view.EggView(
                config_id=e.config_id,
                name=self.resolve_egg_name(e),
                count=e.count,
                slots=list(e.slots),
                size=view.egg_size_of(e.slots),
            ))
        out.sort(key=lambda x: x.config_id)
        return out

    def _hatches_view(self, acc: Account) -> list[view.HatchView]:
        now = time.time()
        out: list[view.HatchView] = []
        for h in acc.hatches.values():
            end = h.end_at
            done = h.done or (end > 0 and now > end)
            out.append(view.HatchView(
                config_id=h.egg.config_id,
                name=self.resolve_egg_name(h.egg),
                end_at=end,
                done=done,
                remain=(end - now) if end > 0 else 0.0,
            ))
        out.sort(key=lambda x: (x.done, x.end_at if x.end_at else 1e18))
        return out

    def _home_empty_note(self) -> str:
        if self.stats.get("msg", 0) == 0:
            return "尚未捕获到游戏流量(需在游戏内重新登录以建立会话密钥)"
        return "等待场景同步…"

    def _recent_msgs(self, n: int) -> list[Msg]:
        return list(self.recent[-n:]) if n else list(self.recent)

    def _bump_stat(self, k: str) -> None:
        self.stats[k] = self.stats.get(k, 0) + 1

    def _save_vault_dirty(self) -> None:
        if self.store is not None:
            try:
                self.store.save_dirty()
            except OSError:
                pass

    def _ingest_battle(self, m: Msg) -> None:
        """处理战斗结束通知。"""
        mt = pbwire.decode(m.app_body)
        with self.mu:
            acc = self._active_account_locked()
            if acc is None:
                return
            b = acc.battle
            if b is None:
                b = battle.Battle()
                acc.battle = b
            b.pvp = battle.battle_is_pvp(mt)
            b.turn = mt.u64(3)[0]
            units = battle.battle_units(mt)
            scene.fill_unit_names(units, scene.scene_acts(m.app_body))
            if units:
                b.units = units
                b.teams = battle.battle_teams(units)
                players = battle.battle_players(mt)
                if len(players) >= 2:
                    b.my_uid, b.enemy_uid = players[0], players[1]
            b.finished = True
            acc.updated = time.time()
            self._bump_stat("battle")


def _parse_login(body: bytes) -> tuple[int, str]:
    """从 ZONE_LOGIN_RSP 提取 (uid, 名称)。"""
    m = pbwire.decode(body)
    uid, _ = m.u64(1)
    name = ""
    f = m.get(2)
    if f is not None and f.kind == pbwire.Kind.TEXT:
        name = f.text.strip()
    return uid, name


def debug_summary(m: Msg) -> str:
    """消息的调试摘要(操作码 + 方向 + body 大小)。"""
    return (f"{opname.lookup(m.opcode)} {m.direction} "
            f"body={len(m.app_body)}B session={m.session}")


def remote_of(m: Msg) -> str:
    """会话串里的对端(服务器)地址。"""
    server, _, _ = m.session.partition("|")
    return server
