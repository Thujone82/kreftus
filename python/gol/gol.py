#!/usr/bin/env python3
"""GoLPy — Conway's Game of Life — entry point."""

from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

_ROOT = Path(__file__).resolve().parent
if str(_ROOT) not in sys.path:
    sys.path.insert(0, str(_ROOT))

from gol.config import application_dir
from gol.console import ensure_stdio, hide_owned_console
from gol.help_text import build_parser


def _launch_companion_tui(raw_argv: list[str]) -> int:
    """Forward -tui from windowed gol.exe to companion gol-tui.exe if present."""
    tui_exe = application_dir() / "gol-tui.exe"
    if sys.platform == "win32" and tui_exe.is_file():
        forwarded = [arg for arg in raw_argv if arg != "-tui"]
        creationflags = getattr(subprocess, "CREATE_NEW_CONSOLE", 0)
        subprocess.Popen([str(tui_exe), *forwarded], creationflags=creationflags)
        return 0

    ensure_stdio(attach_parent=True)
    print(
        "TUI mode requires textual (or gol-tui.exe alongside gol.exe).",
        file=sys.stderr,
    )
    return 1


def main(argv: list[str] | None = None) -> int:
    raw_argv = list(sys.argv[1:] if argv is None else argv)
    ensure_stdio(attach_parent=bool(raw_argv))
    args = build_parser(tui_only=False).parse_args(raw_argv)
    speed = max(10, min(200, args.speed))
    if args.tui:
        try:
            from gol.ui.tui.app import run_tui
        except ModuleNotFoundError as exc:
            if exc.name == "textual" or (exc.name and exc.name.startswith("textual.")):
                return _launch_companion_tui(raw_argv)
            raise

        run_tui(
            mode=args.mode,  # type: ignore[arg-type]
            pattern=args.pattern,
            speed=speed,
            density=args.density,  # type: ignore[arg-type]
            debug=args.debug,
        )
    else:
        if not args.debug:
            hide_owned_console()
        os.environ.setdefault("PYGAME_HIDE_SUPPORT_PROMPT", "1")
        from gol.ui.app import run_app

        run_app(
            mode=args.mode,  # type: ignore[arg-type]
            pattern=args.pattern,
            speed=speed,
            debug=args.debug,
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
