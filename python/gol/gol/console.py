"""Windows console management so GUI launches do not show a console window."""

from __future__ import annotations

import ctypes
import os
import sys
from typing import TextIO

_ATTACH_PARENT_PROCESS = 0xFFFFFFFF
_PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
_SW_HIDE = 0
_PYTHON_LAUNCHERS = frozenset({"py.exe", "pyw.exe"})


def _is_tty(stream: TextIO | None) -> bool:
    if stream is None:
        return False
    try:
        return bool(stream.isatty())
    except (AttributeError, OSError, ValueError):
        return False


def _redirect_stream_to_devnull(attr: str) -> None:
    setattr(sys, attr, open(os.devnull, "w", encoding="utf-8"))


def _get_process_basename(kernel32: ctypes.WinDLL, pid: int) -> str | None:
    handle = kernel32.OpenProcess(_PROCESS_QUERY_LIMITED_INFORMATION, False, pid)
    if not handle:
        return None
    try:
        buf = ctypes.create_unicode_buffer(32768)
        size = ctypes.c_uint32(len(buf))
        if not kernel32.QueryFullProcessImageNameW(handle, 0, buf, ctypes.byref(size)):
            return None
        return os.path.basename(buf.value).lower()
    finally:
        kernel32.CloseHandle(handle)


def _get_console_pids(kernel32: ctypes.WinDLL) -> list[int]:
    capacity = 16
    buf = (ctypes.c_uint32 * capacity)()
    count = int(kernel32.GetConsoleProcessList(buf, capacity))
    if count == 0:
        return []
    if count > capacity:
        buf = (ctypes.c_uint32 * count)()
        count = int(kernel32.GetConsoleProcessList(buf, count))
    return [int(buf[i]) for i in range(count)]


def _configure_stream_encoding(stream: TextIO | None) -> None:
    if stream is None or not hasattr(stream, "reconfigure"):
        return
    try:
        if _is_tty(stream):
            stream.reconfigure(errors="replace")
        else:
            stream.reconfigure(encoding="utf-8", errors="replace")
    except (AttributeError, OSError, ValueError):
        pass


def ensure_stdio(*, attach_parent: bool = False) -> bool:
    """Ensure sys.stdout and sys.stderr are writable in windowed Windows builds.

    When a PyInstaller executable is built with --noconsole, sys.stdout and
    sys.stderr are None unless redirected. If attach_parent is True, tries to
    attach to an existing parent terminal (never creating a new console window).
    Any stream still None is bound to os.devnull so argparse/print cannot crash.
    Existing Windows stdio streams are also reconfigured so Unicode help text
    cannot raise UnicodeEncodeError on redirected cp1252 pipes.
    """
    if sys.platform != "win32":
        return False

    attached = False
    if (sys.stdout is None or sys.stderr is None) and attach_parent:
        kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
        if kernel32.AttachConsole(_ATTACH_PARENT_PROCESS):
            attached = True
            for attr in ("stdout", "stderr"):
                if getattr(sys, attr) is None:
                    try:
                        setattr(
                            sys,
                            attr,
                            open("CONOUT$", "w", encoding="utf-8", errors="replace"),
                        )
                    except OSError:
                        pass

    for attr in ("stdout", "stderr"):
        stream = getattr(sys, attr)
        if stream is None:
            _redirect_stream_to_devnull(attr)
        else:
            _configure_stream_encoding(stream)

    return attached


def hide_owned_console() -> bool:
    """Close or hide a console window spawned exclusively for this GUI launch.

    Only acts on Windows when running unfrozen (gol.py / gol.pyz). If the
    console is shared with an interactive shell (cmd, PowerShell, etc.), it is
    left untouched.
    """
    if sys.platform != "win32" or getattr(sys, "frozen", False):
        return False

    kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
    pids = _get_console_pids(kernel32)
    if not pids:
        return False

    self_pid = os.getpid()
    parent_pid = os.getppid()
    pid_set = set(pids)

    if pid_set == {self_pid}:
        owned_via_launcher = False
    elif pid_set == {self_pid, parent_pid}:
        parent_name = _get_process_basename(kernel32, parent_pid)
        if parent_name not in _PYTHON_LAUNCHERS:
            return False
        owned_via_launcher = True
    else:
        return False

    if owned_via_launcher:
        hwnd = kernel32.GetConsoleWindow()
        if hwnd:
            user32 = ctypes.WinDLL("user32", use_last_error=True)
            user32.ShowWindow(hwnd, _SW_HIDE)

    for attr in ("stdout", "stderr"):
        stream = getattr(sys, attr)
        if stream is None or _is_tty(stream):
            _redirect_stream_to_devnull(attr)

    kernel32.FreeConsole()
    return True
