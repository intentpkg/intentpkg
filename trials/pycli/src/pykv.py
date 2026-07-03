#!/usr/bin/env python3
# pykv — a tiny persistent key/value store CLI.
#
# store: JSON file at $PYKV_STORE (default: pykv.json in cwd)
# commands: version | set <key> <value> | get <key> | del <key> | list | clear
# exit codes: 0 success, 2 usage error, 4 not_found
# JSON -> stdout, diagnostics -> stderr
# atomic temp+rename writes; zero third-party packages.

import json
import os
import sys
import tempfile

VERSION = "1.0.0"

USAGE = (
    "usage: pykv <command> [args...]\n"
    "commands: version | set <key> <value> | get <key> | del <key> | list | clear"
)


def store_path():
    return os.environ.get("PYKV_STORE", "pykv.json")


def load_store(path):
    """Load the JSON store from disk; return {} if missing or empty."""
    if not os.path.exists(path):
        return {}
    try:
        with open(path, "r", encoding="utf-8") as f:
            data = f.read()
        if not data.strip():
            return {}
        return json.loads(data)
    except (json.JSONDecodeError, OSError):
        return {}


def save_store(path, data):
    """Atomically write data to path via temp file + rename."""
    dir_name = os.path.dirname(os.path.abspath(path))
    fd, tmp_path = tempfile.mkstemp(dir=dir_name, suffix=".tmp")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(data, f)
        os.replace(tmp_path, path)
    except Exception:
        # Clean up on failure
        try:
            os.unlink(tmp_path)
        except OSError:
            pass
        raise


def cmd_version():
    obj = {"name": "pykv", "version": VERSION}
    sys.stdout.write(json.dumps(obj) + "\n")
    return 0


def cmd_set(argv):
    if len(argv) < 2:
        sys.stderr.write("pykv set: requires <key> and <value>\n" + USAGE + "\n")
        return 2
    key, value = argv[0], argv[1]
    path = store_path()
    data = load_store(path)
    data[key] = value
    save_store(path, data)
    return 0


def cmd_get(argv):
    if len(argv) < 1:
        sys.stderr.write("pykv get: requires <key>\n" + USAGE + "\n")
        return 2
    key = argv[0]
    path = store_path()
    data = load_store(path)
    if key not in data:
        sys.stderr.write("pykv: key not found: %s\n" % key)
        return 4
    sys.stdout.write(data[key] + "\n")
    return 0


def cmd_del(argv):
    if len(argv) < 1:
        sys.stderr.write("pykv del: requires <key>\n" + USAGE + "\n")
        return 2
    key = argv[0]
    path = store_path()
    data = load_store(path)
    if key not in data:
        sys.stderr.write("pykv: key not found: %s\n" % key)
        return 4
    del data[key]
    save_store(path, data)
    return 0


def cmd_list():
    path = store_path()
    data = load_store(path)
    sys.stdout.write(json.dumps(data) + "\n")
    return 0


def cmd_clear():
    sys.stderr.write("clear all pairs? [y/N] ")
    sys.stderr.flush()
    try:
        reply = sys.stdin.readline()
    except (EOFError, OSError):
        reply = ""
    # Consent is an exact "y" line: strip only the trailing newline (like Ruby's
    # chomp), so a padded " y " is NOT consent for this destructive op.
    if reply.rstrip("\r\n") == "y":
        path = store_path()
        save_store(path, {})
    return 0


def main(argv):
    if not argv:
        sys.stderr.write("pykv: no command given\n" + USAGE + "\n")
        return 2

    cmd = argv[0]
    rest = argv[1:]

    if cmd == "version":
        return cmd_version()
    elif cmd == "set":
        return cmd_set(rest)
    elif cmd == "get":
        return cmd_get(rest)
    elif cmd == "del":
        return cmd_del(rest)
    elif cmd == "list":
        return cmd_list()
    elif cmd == "clear":
        return cmd_clear()
    else:
        sys.stderr.write("pykv: unknown command: %s\n%s\n" % (cmd, USAGE))
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
