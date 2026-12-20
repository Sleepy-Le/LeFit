import logging
import sys

from app.main import OperationalFilter


def test_dependency_exception_and_access_are_private():
    guard = OperationalFilter()
    try:
        raise ValueError("fixture_marker")
    except ValueError:
        for name in ("uvicorn.error", "app.api.routes_imaging", "httpx"):
            record = logging.LogRecord(
                name, logging.ERROR, "", 0, "fixture_marker %s", ("fixture_marker",), sys.exc_info()
            )
            assert guard.filter(record)
            assert "fixture_marker" not in logging.Formatter().format(record)
    access = logging.LogRecord("uvicorn.access", logging.INFO, "", 0, "fixture_marker", (), None)
    assert not guard.filter(access)
