"""settings: 程序设置:exe 目录旁 settings.json 持久化。"""
from __future__ import annotations

import json
import os
import sys
from dataclasses import dataclass, fields

from .petrange import parse_blood_skills, parse_level_skills, parse_pet_ranges_text


@dataclass
class Settings:
    """用户可调配置。"""
    device: str = ""        # 抓包网卡(空=自动)
    port: int = 8195        # 游戏服端口
    win_x: int = -1         # 窗口位置(记忆)
    win_y: int = -1
    display_secs: int = 30  # 空闲隐藏秒数(0=常显)
    dump: bool = False      # 落盘原始抓包
    pet_ranges: str = ""    # 段位配置文本
    level_skill: str = ""   # 等级技能文本
    blood_skill: str = ""   # 血脉技能文本

    def pet_ranges_table(self):
        return parse_pet_ranges_text(self.pet_ranges)

    def level_skills(self):
        return parse_level_skills(self.level_skill)

    def blood_skill_list(self) -> list[str]:
        """血脉技能;配置为空时用内置表。"""
        if self.blood_skill.strip():
            return parse_blood_skills(self.blood_skill)
        from .blood import BLOOD_SKILL_SET
        return list(BLOOD_SKILL_SET.keys())


def exe_dir() -> str:
    """返回主脚本所在目录(冻结运行时取 exe 目录)。"""
    if getattr(sys, "frozen", False):
        return os.path.dirname(os.path.abspath(sys.executable))
    return os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def exe_path(name: str) -> str:
    return os.path.join(exe_dir(), name)


def asset_dir() -> str:
    """只读资源目录(PyInstaller 解包目录;源码运行时等同 exe_dir)。"""
    base = getattr(sys, "_MEIPASS", None)
    if base:
        return base
    return exe_dir()


def asset_path(name: str) -> str:
    return os.path.join(asset_dir(), name)


def settings_path() -> str:
    return os.path.join(exe_dir(), "settings.json")


def default_settings() -> Settings:
    return Settings(port=8195, display_secs=30)


def load_settings() -> Settings:
    """读取设置;缺失/损坏回退默认。"""
    st = default_settings()
    try:
        with open(settings_path(), "r", encoding="utf-8") as fh:
            data = json.load(fh)
        if isinstance(data, dict):
            names = {f.name for f in fields(Settings)}
            for k, v in data.items():
                if k in names:
                    setattr(st, k, v)
    except (OSError, json.JSONDecodeError):
        pass
    if st.port <= 0:
        st.port = 8195
    if st.display_secs < 0:
        st.display_secs = 0
    return st


def save_settings(st: Settings) -> None:
    try:
        with open(settings_path(), "w", encoding="utf-8") as fh:
            json.dump(st.__dict__, fh, ensure_ascii=False, indent=2)
    except OSError:
        pass


def window_pos(st: Settings) -> tuple[int, int]:
    """记忆的窗口位置(负值按屏幕默认)。"""
    return st.win_x, st.win_y
