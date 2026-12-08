"""Git ignore rules: secrets bahar rahein, example file andar aaye."""
import shutil
import subprocess
from pathlib import Path

import pytest

REPO = Path(__file__).resolve().parents[2]

pytestmark = pytest.mark.skipif(
    shutil.which("git") is None or not (REPO / ".git").exists(),
    reason="git repo nahi mila",
)


def is_ignored(path: str) -> bool:
    # exit code 0 = ignored, 1 = not ignored
    result = subprocess.run(["git", "check-ignore", "-q", path], cwd=REPO, check=False)
    assert result.returncode in (0, 1), f"git check-ignore fail: {result.returncode}"
    return result.returncode == 0


@pytest.mark.parametrize("path", [
    "scrapers/.env",
    ".env",
    "scrapers/.env.local",
    "scrapers/.env.production",
    "scrapers/ipo_scrapers.egg-info/PKG-INFO",
    "scrapers/.venv/pyvenv.cfg",
    "scrapers/eipo_samples/ipomaster.json",
    "EIPO-WEB API_Ver1.20.7.pdf",
])
def test_secret_and_build_files_are_ignored(path):
    assert is_ignored(path)


def test_env_example_is_not_ignored():
    assert not is_ignored("scrapers/.env.example")


def test_env_example_exists_and_has_no_values():
    lines = (REPO / "scrapers" / ".env.example").read_text(encoding="utf-8").splitlines()
    pairs = [ln.split("=", 1) for ln in lines if ln.strip() and not ln.startswith("#")]
    assert {k for k, _ in pairs} == {
        "SUPABASE_URL", "SUPABASE_SECRET_KEY", "EIPO_ENV", "EIPO_BASE_URL", "EIPO_MEMBER",
        "EIPO_LOGIN_ID", "EIPO_PASSWORD", "EIPO_QUERY_LOGIN_ID", "EIPO_QUERY_PASSWORD"}
    for key, value in pairs:
        assert value in ("", "https://xxxxxxxx.supabase.co"), f"{key} me asli value nahi honi chahiye"
