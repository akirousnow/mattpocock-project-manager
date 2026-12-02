#!/usr/bin/env python3
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

review = Path(__file__).resolve().parent
project = review.parents[2]
snapshot = Path(tempfile.mkdtemp(prefix="matt-skills-review-"))
shutil.copytree(project / "internal", snapshot / "internal")
for name in ("main.go", "go.mod", "go.sum"):
    shutil.copy2(project / name, snapshot / name)
for name, package in (("model_test.go", "model"), ("ui_test.go", "uiapp")):
    shutil.copy2(review / "checks" / name, snapshot / "internal" / package / "upstream_review_test.go")
env = os.environ.copy()
for key in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NO_LAZY_FETCH"):
    env.pop(key, None)
env["GIT_CONFIG_GLOBAL"] = os.devnull
env["GIT_CONFIG_NOSYSTEM"] = "1"
command = ["go", "test", "./internal/model", "./internal/uiapp", "-run", "^TestReview", "-v", "-count=1"]
print(f"Snapshot: {snapshot}", flush=True)
result = subprocess.run(command, cwd=snapshot, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
(review / "last-run.log").write_text(result.stdout)
print(result.stdout, end="")
sys.exit(result.returncode)
