# /// script
# requires-python = ">=3.12"
# ///
"""Print the next release tag, or nothing if no release-relevant files changed since the last tag."""

import fnmatch
import subprocess

RELEASE_FILES = ["*.go", "go.mod", "go.sum", "winres/*", "installer/*", "assets/icon/*.ico", ".goreleaser.yaml"]


def git(*args: str) -> str:
    return subprocess.run(["git", *args], capture_output=True, text=True, check=True).stdout.strip()


tags = git("tag", "--list", "v*", "--sort=-v:refname").splitlines()
if not tags:
    print("v0.1.0")
elif not git("tag", "--points-at", "HEAD", "v*"):
    changed = git("diff", "--name-only", tags[0], "HEAD").splitlines()
    if any(fnmatch.fnmatch(f, p) for f in changed for p in RELEASE_FILES):
        major, minor, patch = tags[0].removeprefix("v").split(".")
        print(f"v{major}.{minor}.{int(patch) + 1}")
