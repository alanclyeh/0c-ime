"""Use the production controller with a headless host and an isolated socket.

Only the framework import, session factory, live keyboard state and global
mouse monitor change. Event
handling, queueing, failure recovery and rendering remain the production
implementation. Real modifier presses on the Mac running the test must not
change how the synthetic Shift taps are timed.
"""
from pathlib import Path
import sys

source = Path(sys.argv[1]).read_text()
for before, after, count in (
    ("import InputMethodKit\n", "", 1),
    ("EngineHost.shared.session", "ControllerTestHost.session", 1),
    ("CGEventSource.", "IdleKeyboard.", 3),
    ("NSEvent.addGlobalMonitorForEvents", "TestMouseMonitor.add", 1),
    ("NSEvent.removeMonitor", "TestMouseMonitor.remove", 1),
):
    if source.count(before) != count:
        raise SystemExit(f"expected {count} controller dependencies: {before!r}")
    source = source.replace(before, after)
Path(sys.argv[2]).write_text(source)
