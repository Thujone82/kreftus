"""Tests for Windows console suppression in GUI mode."""

from __future__ import annotations

import io
import sys
import unittest
from unittest import mock

import gol as gol_pkg
from gol import console as gol_console


class _FakeKernel32:
    def __init__(
        self,
        *,
        pids: list[int] | None = None,
        hwnd: int = 0,
        attach_result: int = 0,
    ) -> None:
        self.pids = pids or []
        self.hwnd = hwnd
        self.attach_result = attach_result
        self.attach_calls: list[int] = []
        self.free_calls = 0

    def AttachConsole(self, pid: int) -> int:
        self.attach_calls.append(pid)
        return self.attach_result

    def GetConsoleWindow(self) -> int:
        return self.hwnd

    def FreeConsole(self) -> int:
        self.free_calls += 1
        return 1


class _FakeUser32:
    def __init__(self) -> None:
        self.show_calls: list[tuple[int, int]] = []

    def ShowWindow(self, hwnd: int, cmd: int) -> int:
        self.show_calls.append((hwnd, cmd))
        return 1


class TestConsoleHelpers(unittest.TestCase):
    def test_ensure_stdio_binds_none_streams_to_devnull_without_attaching(self) -> None:
        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "stdout", None),
            mock.patch.object(sys, "stderr", None),
            mock.patch.object(gol_console.ctypes, "WinDLL") as windll,
        ):
            attached = gol_console.ensure_stdio(attach_parent=False)
            self.assertFalse(attached)
            windll.assert_not_called()
            self.assertIsNotNone(sys.stdout)
            self.assertIsNotNone(sys.stderr)
            sys.stdout.close()
            sys.stderr.close()

    def test_ensure_stdio_attaches_parent_when_requested_and_falls_back_on_failure(self) -> None:
        fake_k32 = _FakeKernel32(attach_result=0)
        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "stdout", None),
            mock.patch.object(sys, "stderr", None),
            mock.patch.object(gol_console.ctypes, "WinDLL", return_value=fake_k32),
        ):
            attached = gol_console.ensure_stdio(attach_parent=True)
            self.assertFalse(attached)
            self.assertEqual(fake_k32.attach_calls, [gol_console._ATTACH_PARENT_PROCESS])
            self.assertIsNotNone(sys.stdout)
            self.assertIsNotNone(sys.stderr)
            sys.stdout.close()
            sys.stderr.close()

    def test_ensure_stdio_reconfigures_non_tty_streams_to_utf8(self) -> None:
        fake_out = mock.MagicMock()
        fake_out.isatty.return_value = False
        fake_err = mock.MagicMock()
        fake_err.isatty.return_value = True
        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "stdout", fake_out),
            mock.patch.object(sys, "stderr", fake_err),
        ):
            attached = gol_console.ensure_stdio(attach_parent=False)
            self.assertFalse(attached)
            fake_out.reconfigure.assert_called_once_with(encoding="utf-8", errors="replace")
            fake_err.reconfigure.assert_called_once_with(errors="replace")

    def test_hide_owned_console_frees_when_only_self_attached(self) -> None:
        fake_k32 = _FakeKernel32(pids=[101])
        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "frozen", False, create=True),
            mock.patch.object(gol_console.os, "getpid", return_value=101),
            mock.patch.object(gol_console.os, "getppid", return_value=50),
            mock.patch.object(gol_console.ctypes, "WinDLL", return_value=fake_k32),
            mock.patch.object(gol_console, "_get_console_pids", return_value=[101]),
        ):
            self.assertTrue(gol_console.hide_owned_console())
            self.assertEqual(fake_k32.free_calls, 1)

    def test_hide_owned_console_hides_and_frees_when_launched_via_py_launcher(self) -> None:
        fake_k32 = _FakeKernel32(pids=[101, 50], hwnd=4242)
        fake_u32 = _FakeUser32()

        def fake_windll(name: str, **_kwargs: object) -> object:
            return fake_k32 if name == "kernel32" else fake_u32

        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "frozen", False, create=True),
            mock.patch.object(gol_console.os, "getpid", return_value=101),
            mock.patch.object(gol_console.os, "getppid", return_value=50),
            mock.patch.object(gol_console.ctypes, "WinDLL", side_effect=fake_windll),
            mock.patch.object(gol_console, "_get_console_pids", return_value=[101, 50]),
            mock.patch.object(gol_console, "_get_process_basename", return_value="py.exe"),
        ):
            self.assertTrue(gol_console.hide_owned_console())
            self.assertEqual(fake_u32.show_calls, [(4242, gol_console._SW_HIDE)])
            self.assertEqual(fake_k32.free_calls, 1)

    def test_hide_owned_console_preserves_interactive_shell(self) -> None:
        fake_k32 = _FakeKernel32(pids=[101, 50], hwnd=4242)
        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "frozen", False, create=True),
            mock.patch.object(gol_console.os, "getpid", return_value=101),
            mock.patch.object(gol_console.os, "getppid", return_value=50),
            mock.patch.object(gol_console.ctypes, "WinDLL", return_value=fake_k32),
            mock.patch.object(gol_console, "_get_console_pids", return_value=[101, 50]),
            mock.patch.object(gol_console, "_get_process_basename", return_value="pwsh.exe"),
        ):
            self.assertFalse(gol_console.hide_owned_console())
            self.assertEqual(fake_k32.free_calls, 0)

    def test_hide_owned_console_skips_when_frozen(self) -> None:
        with (
            mock.patch.object(sys, "platform", "win32"),
            mock.patch.object(sys, "frozen", True, create=True),
            mock.patch.object(gol_console.ctypes, "WinDLL") as windll,
        ):
            self.assertFalse(gol_console.hide_owned_console())
            windll.assert_not_called()


class TestEntryPointConsoleDispatch(unittest.TestCase):
    def _load_gol_entry(self):
        import importlib.util
        from pathlib import Path

        spec = importlib.util.spec_from_file_location(
            "gol_entry_test",
            Path(gol_pkg.__file__).resolve().parent.parent / "gol.py",
        )
        assert spec is not None and spec.loader is not None
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        return mod

    def test_gui_mode_hides_owned_console(self) -> None:
        entry = self._load_gol_entry()
        fake_app_mod = mock.MagicMock()
        with (
            mock.patch.object(entry, "ensure_stdio"),
            mock.patch.object(entry, "hide_owned_console") as hide_mock,
            mock.patch.dict(sys.modules, {"gol.ui.app": fake_app_mod}),
        ):
            rc = entry.main([])
            self.assertEqual(rc, 0)
            hide_mock.assert_called_once()
            fake_app_mod.run_app.assert_called_once()

    def test_gui_debug_mode_keeps_console(self) -> None:
        entry = self._load_gol_entry()
        fake_app_mod = mock.MagicMock()
        with (
            mock.patch.object(entry, "ensure_stdio"),
            mock.patch.object(entry, "hide_owned_console") as hide_mock,
            mock.patch.dict(sys.modules, {"gol.ui.app": fake_app_mod}),
        ):
            rc = entry.main(["-debug"])
            self.assertEqual(rc, 0)
            hide_mock.assert_not_called()
            fake_app_mod.run_app.assert_called_once()

    def test_tui_mode_keeps_console(self) -> None:
        entry = self._load_gol_entry()
        fake_tui_mod = mock.MagicMock()
        with (
            mock.patch.object(entry, "ensure_stdio"),
            mock.patch.object(entry, "hide_owned_console") as hide_mock,
            mock.patch.dict(sys.modules, {"gol.ui.tui.app": fake_tui_mod}),
        ):
            rc = entry.main(["-tui"])
            self.assertEqual(rc, 0)
            hide_mock.assert_not_called()
            fake_tui_mod.run_tui.assert_called_once()

    def test_tui_mode_missing_textual_returns_error_when_no_companion_exe(self) -> None:
        entry = self._load_gol_entry()
        stderr = io.StringIO()
        with (
            mock.patch.object(entry, "ensure_stdio"),
            mock.patch.object(entry, "application_dir", return_value=mock.MagicMock(
                __truediv__=lambda _self, _name: mock.MagicMock(is_file=lambda: False)
            )),
            mock.patch.object(sys, "stderr", stderr),
            mock.patch.dict(sys.modules, {"gol.ui.tui.app": None}),
        ):
            # Force ModuleNotFoundError with name='textual'
            real_import = __import__

            def fake_import(name: str, *args: object, **kwargs: object) -> object:
                if name == "gol.ui.tui.app":
                    raise ModuleNotFoundError("No module named 'textual'", name="textual")
                return real_import(name, *args, **kwargs)

            with mock.patch("builtins.__import__", side_effect=fake_import):
                rc = entry.main(["-tui"])
            self.assertEqual(rc, 1)
            self.assertIn("gol-tui.exe", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
