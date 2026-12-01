"""main: rocom-overlay 入口(Python/tkinter 版):抓包 → 世界状态 → 透明置顶窗渲染。

用法:
    .venv/Scripts/python.exe -m overlay.main
(工作目录或 PYTHONPATH 需包含 python/ 这一层)
"""
from __future__ import annotations

import ctypes
import logging
import sys
import threading
import time
import tkinter as tk

if __package__ in (None, ""):
    sys.path.insert(0, __import__("os").path.dirname(
        __import__("os").path.dirname(__import__("os").path.abspath(__file__))))
    from overlay.blood import blood_icon_index, pct_of, trim_num
    from overlay.dump import CaptureDumper, debug_loop, start_debug_dump
    from overlay.settings import (Settings, asset_path, exe_path, load_settings,
                                  save_settings)
    from rocom_sniff import opname, petinfo, petnames, pump, sniff, vault
    from rocom_sniff.capture import Engine
else:
    from .blood import blood_icon_index, pct_of, trim_num
    from .dump import CaptureDumper, debug_loop, start_debug_dump
    from .settings import (Settings, asset_path, exe_path, load_settings,
                           save_settings)
    from rocom_sniff import opname, petinfo, petnames, pump, sniff, vault
    from rocom_sniff.capture import Engine

log = logging.getLogger("rocom.overlay")

WIN_W, WIN_H = 460, 520
TICK_MS = 200          # 采集节拍(对应 Go 版 SetTimer 200ms)
BG_KEY = "#ff00ff"     # 透明键色
OUTLINE = "#303030"
FG = "#ffffff"
SHINY_ICON = "★"

_pet_db = None
_pet_db_lock = threading.Lock()


def pet_db():
    """惰性图鉴句柄(渲染线程只读)。"""
    global _pet_db
    with _pet_db_lock:
        if _pet_db is None:
            try:
                _pet_db = petinfo.load()
            except Exception:
                pass
        return _pet_db


class Row:
    """一行待渲染内容。"""

    __slots__ = ("text", "icon", "shiny", "big")

    def __init__(self, text: str, icon: int = 0, shiny: bool = False,
                 big: bool = False) -> None:
        self.text = text
        self.icon = icon
        self.shiny = shiny
        self.big = big

    def __eq__(self, o: object) -> bool:
        return (isinstance(o, Row) and self.text == o.text and
                self.icon == o.icon and self.shiny == o.shiny and self.big == o.big)


class AppState:
    """窗口与应用的共享状态。"""

    def __init__(self, col: sniff.Collector, st: Settings,
                 dumper: CaptureDumper | None) -> None:
        self.mu = threading.Lock()
        self.col = col
        self.st = st
        self.dumper = dumper
        self.rows: list[Row] = []
        self.last_act = time.time()
        self.visible = True
        self.spectating = False


def single_instance_ok() -> bool:
    """单实例互斥;已有实例返回 False。"""
    ERROR_ALREADY_EXISTS = 183
    k32 = ctypes.windll.kernel32
    k32.CreateMutexW.restype = ctypes.c_void_p
    k32.CreateMutexW.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.c_wchar_p]
    h = k32.CreateMutexW(None, 0, r"Local\rocom-overlay-single-py")
    if not h:
        return True
    return k32.GetLastError() != ERROR_ALREADY_EXISTS


def setup_log() -> None:
    handlers: list = [logging.StreamHandler(sys.stderr)]
    try:
        handlers.append(logging.FileHandler(exe_path("overlay.log"),
                                            encoding="utf-8"))
    except OSError:
        pass
    logging.basicConfig(level=logging.INFO, handlers=handlers,
                        format="%(asctime)s %(levelname)s %(message)s")


# ---- 行生成(与 Go 版 main.go 同构) ----

def rows_from_world(w: sniff.view.World) -> list[Row]:
    """把世界快照转成展示行。"""
    rows: list[Row] = []
    rows.append(Row(
        f"消息 {w.stats.get('msg', 0)}  蛋 {len(w.eggs)}  "
        f"孵化 {len(w.hatches)}  场景 {w.home.count}人", big=True))
    for n in w.notes:
        rows.append(Row(n))

    if w.battle is not None:
        rows.extend(battle_rows(w.battle))

    rows.extend(pet_rows(w))

    for h in w.hatches:
        if not h.done and h.remain > 0:
            t = "剩余 " + rel_time(h.remain)
        else:
            t = "已可孵化"
        rows.append(Row(f"孵: {h.name} {t}"))

    for e in w.eggs:
        rows.append(Row(f"蛋: {e.name} x{e.count} {e.size}"))

    if w.home.count > 0:
        rows.append(Row(f"— 场景 {w.home.count} 人 —"))
        for ac in w.home.actors:
            name = ac.name or str(ac.uid)
            rows.append(Row(f"  {name}"))

    if w.recent:
        last = w.recent[-1]
        rows.append(Row("最近: " + sniff.debug_summary(last)))
    return rows


def battle_rows(b) -> list[Row]:
    """战斗行。"""
    rows: list[Row] = []
    tag = "PVP战斗" if b.pvp else "战斗"
    rows.append(Row(f"— {tag} 回合{b.turn} —", big=True))
    for u in b.units:
        side = "敌方" if u.side == 1 else "我方"
        pct = pct_of(u.hp, u.max_hp)
        rows.append(Row(
            f"{side} {pet_unit_name(u)} Lv{u.level} "
            f"{trim_num(u.hp)}/{trim_num(u.max_hp)} {pct}%",
            icon=blood_icon_index(pct), shiny=u.shiny))
    return rows


def pet_unit_name(u) -> str:
    """单位显示名。"""
    if u.name:
        return u.name
    if u.real_name:
        return u.real_name
    return petnames.Table.get(u.species, str(u.species))


def pet_rows(w: sniff.view.World) -> list[Row]:
    """场景中敌方/他人精灵信息(带图鉴属性)。"""
    rows: list[Row] = []
    db = pet_db()
    for ac in w.home.actors:
        if ac.species == 0:
            continue
        line = pet_name(ac.species, ac.name)
        if db is not None:
            p = db.avatar_of_species(ac.species)
            if p is not None:
                line += f" 属性:{p.elem} 组:{p.egg_group}"
        if ac.level > 0:
            line += f" Lv{ac.level}"
        rows.append(Row(line, shiny=ac.shiny))
    return rows


def pet_name(species: int, fallback: str) -> str:
    """精灵显示名。"""
    if fallback:
        return fallback
    return petnames.Table.get(species, f"#{species}")


def rel_time(seconds: float) -> str:
    """时长显示。"""
    m = int(round(seconds / 60.0))
    h, m = divmod(m, 60)
    if h > 0:
        return f"{h}h{m:02d}m"
    return f"{m}m"


def idle_placeholder() -> list[Row]:
    return [Row("等待游戏流量…(需要 Npcap + 游戏内重新登录)")]


# ---- 抓包线程 ----

def start_capture(col: sniff.Collector, st: Settings,
                  stop: threading.Event) -> None:
    """建引擎、打开包源并驱动 Collector(阻塞,放线程里跑)。"""
    eng = Engine(st.port)
    col.add_engine(eng)
    while not stop.is_set():
        device = st.device or pump.auto_select()
        try:
            src = pump.live(device, st.port)
        except Exception as e:
            log.warning("抓包源打开失败(3s 后重试): %s", e)
            if stop.wait(3.0):
                return
            continue
        log.info("抓包开始: port=%d device=%s", st.port, device or "(自动)")
        try:
            eng.process(src)
        except Exception as e:
            log.warning("抓包源异常: %s", e)
        log.info("抓包源结束,重试")
        if stop.wait(1.0):
            return


# ---- tkinter 窗口 ----

class OverlayWindow:
    """透明置顶窗(UpdateLayeredWindow 的 tkinter 等价实现)。"""

    def __init__(self, app: AppState) -> None:
        self.app = app
        self.root = tk.Tk()
        self.root.title("rocom-overlay")
        self.root.overrideredirect(True)
        self.root.attributes("-topmost", True)
        try:
            self.root.attributes("-transparentcolor", BG_KEY)
        except tk.TclError:
            pass
        self.root.configure(bg=BG_KEY)
        x, y = app.st.win_x, app.st.win_y
        if x < 0 or y < 0:
            x, y = 60, 80
        self.root.geometry(f"{WIN_W}x{WIN_H}+{x}+{y}")

        self.canvas = tk.Canvas(self.root, width=WIN_W, height=WIN_H,
                                bg=BG_KEY, highlightthickness=0)
        self.canvas.pack(fill="both", expand=True)

        self.font_text = ("Microsoft YaHei UI", 12)
        self.font_big = ("Microsoft YaHei UI", 15, "bold")

        self._icons: dict[int, tk.PhotoImage] = {}
        self._load_icons()

        self._drag = None
        self.canvas.bind("<Button-1>", self._on_press)
        self.canvas.bind("<B1-Motion>", self._on_motion)
        self.canvas.bind("<ButtonRelease-1>", self._on_release)
        self.canvas.bind("<Button-3>", self._on_menu)

        self.menu = tk.Menu(self.root, tearoff=0)
        self.menu.add_command(label="显示 / 隐藏", command=self.toggle_visible)
        self.menu.add_command(label="观战模式", command=self.toggle_spectate)
        self.menu.add_command(label="退出", command=self.quit)

        self._hub_ch = app.col.hub_().subscribe()
        self.root.after(TICK_MS, self._tick)

    # -- 图标 --

    def _load_icons(self) -> None:
        import os
        icons_dir = asset_path(os.path.join("assets", "blood_icons"))
        for i in range(1, 25):
            p = os.path.join(icons_dir, f"{i}.png")
            if os.path.exists(p):
                try:
                    self._icons[i] = tk.PhotoImage(file=p)
                except tk.TclError:
                    pass

    # -- 拖动 --

    def _on_press(self, ev) -> None:
        self._drag = (ev.x, ev.y, self.root.winfo_x(), self.root.winfo_y())

    def _on_motion(self, ev) -> None:
        if self._drag is None:
            return
        dx, dy, ox, oy = self._drag
        self.root.geometry(f"+{ox + ev.x - dx}+{oy + ev.y - dy}")

    def _on_release(self, _ev) -> None:
        if self._drag is not None:
            self.app.st.win_x = self.root.winfo_x()
            self.app.st.win_y = self.root.winfo_y()
            save_settings(self.app.st)
        self._drag = None

    def _on_menu(self, _ev) -> None:
        try:
            self.menu.tk_popup(_ev.x_root, _ev.y_root)
        finally:
            self.menu.grab_release()

    # -- 菜单动作 --

    def toggle_visible(self) -> None:
        with self.app.mu:
            vis = self.app.visible
        if vis:
            self.stop_display()
        else:
            self.resume_display()

    def toggle_spectate(self) -> None:
        with self.app.mu:
            self.app.spectating = not self.app.spectating

    def stop_display(self) -> None:
        with self.app.mu:
            self.app.visible = False
        self.root.withdraw()

    def resume_display(self) -> None:
        with self.app.mu:
            self.app.visible = True
            self.app.last_act = time.time()
        self.root.deiconify()

    def quit(self) -> None:
        save_settings(self.app.st)
        self.root.destroy()

    # -- 主循环 --

    def _tick(self) -> None:
        self._hub_ch.poll()  # hub 信号合并进同一采集节拍
        self.collect()
        if self.root.winfo_exists():
            self.root.after(TICK_MS, self._tick)

    def collect(self) -> None:
        """拉取世界快照,生成行并渲染;空闲超时隐藏。"""
        app = self.app
        w = app.col.world_view()
        rows = rows_from_world(w)
        with app.mu:
            changed = rows != app.rows
            app.rows = rows
            if changed and rows:
                app.last_act = time.time()
        if app.dumper is not None:
            app.dumper.on_rows([r.text for r in rows])
        # 空闲隐藏
        secs = app.st.display_secs
        if secs > 0 and changed:
            with app.mu:
                idle = time.time() - app.last_act > secs
                vis = app.visible
            if idle and vis:
                self.stop_display()
            elif not idle and not vis:
                self.resume_display()
        self.render_frame()

    def render_frame(self) -> None:
        """按当前 rows 渲染一帧。"""
        app = self.app
        with app.mu:
            rows = list(app.rows)
        if not rows:
            rows = idle_placeholder()
        c = self.canvas
        c.delete("all")
        y = 8
        for r in rows:
            font = self.font_big if r.big else self.font_text
            text = SHINY_ICON + r.text if r.shiny else r.text
            x = 8
            if r.icon > 0 and r.icon in self._icons:
                img = self._icons[r.icon]
                c.create_image(x, y + 2, image=img, anchor="nw")
                x += img.width() + 6
            self._draw_outlined(text, x, y, font)
            y += 34 if r.big else 26

    def _draw_outlined(self, text: str, x: int, y: int, font) -> None:
        """8 方向描边绘制一行文本(等价 GDI 描边)。"""
        c = self.canvas
        for dx, dy in ((-1, 0), (1, 0), (0, -1), (0, 1),
                       (-1, -1), (1, -1), (-1, 1), (1, 1)):
            c.create_text(x + dx, y + dy, text=text, anchor="nw",
                          font=font, fill=OUTLINE)
        c.create_text(x, y, text=text, anchor="nw", font=font, fill=FG)

    def run(self) -> None:
        self.root.mainloop()


def main() -> int:
    setup_log()
    st = load_settings()
    if not single_instance_ok():
        log.info("已有实例在运行,退出")
        return 0

    db = None
    try:
        db = petinfo.load()
        log.info("图鉴数据: %d 精灵 %d 蛋", db.pet_count(), db.egg_count())
    except Exception as e:
        log.warning("图鉴数据加载失败: %s", e)
    store = vault.Vault(exe_path("vault.json"))
    try:
        store.ensure()
    except OSError as e:
        log.warning("账号库初始化失败: %s", e)

    dumper = start_debug_dump(st)
    col = sniff.Collector(db, store)
    app = AppState(col, st, dumper)

    stop = threading.Event()
    threading.Thread(target=start_capture, args=(col, st, stop),
                     daemon=True).start()
    threading.Thread(target=debug_loop, args=(col, dumper, stop),
                     daemon=True).start()

    try:
        win = OverlayWindow(app)
        win.run()
    except Exception as e:
        log.error("致命: %s", e)
        return 1
    finally:
        stop.set()
        if dumper is not None:
            dumper.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
