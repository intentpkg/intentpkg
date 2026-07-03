#!/usr/bin/env python3
"""A tiny persistent key/value store CLI."""

from __future__ import annotations

import json
import os
import sys
import tempfile
from typing import Dict, Iterable, TextIO


NAME = "pykv"
VERSION = "0.1.0"
STORE_ENV = "PYKV_STORE"
STORE_DEFAULT = "pykv.json"

EXIT_SUCCESS = 0
EXIT_USAGE = 2
EXIT_NOT_FOUND = 4


class PykvError(Exception):
    """Base class for user-facing CLI errors."""

    exit_code = EXIT_USAGE


class UsageError(PykvError):
    exit_code = EXIT_USAGE


class NotFoundError(PykvError):
    exit_code = EXIT_NOT_FOUND


def store_path() -> str:
    return os.environ.get(STORE_ENV) or STORE_DEFAULT


def load_store(path: str) -> Dict[str, str]:
    if not os.path.exists(path):
        return {}

    try:
        with open(path, "r", encoding="utf-8") as handle:
            data = json.load(handle)
    except json.JSONDecodeError as exc:
        raise UsageError(f"invalid store JSON: {exc.msg}") from exc
    except OSError as exc:
        raise UsageError(f"cannot read store: {exc}") from exc

    if not isinstance(data, dict):
        raise UsageError("invalid store: expected a JSON object")

    store: Dict[str, str] = {}
    for key, value in data.items():
        if not isinstance(key, str) or not isinstance(value, str):
            raise UsageError("invalid store: keys and values must be strings")
        store[key] = value
    return store


def save_store(path: str, store: Dict[str, str]) -> None:
    directory = os.path.dirname(os.path.abspath(path)) or "."
    tmp_name = None

    try:
        with tempfile.NamedTemporaryFile(
            "w",
            encoding="utf-8",
            dir=directory,
            prefix=".pykv.",
            suffix=".tmp",
            delete=False,
        ) as handle:
            tmp_name = handle.name
            json.dump(store, handle, sort_keys=True, separators=(",", ":"))
            handle.write("\n")
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp_name, path)
    except OSError as exc:
        if tmp_name is not None:
            try:
                os.unlink(tmp_name)
            except OSError:
                pass
        raise UsageError(f"cannot write store: {exc}") from exc


def emit_json(payload: object, stdout: TextIO) -> None:
    stdout.write(json.dumps(payload, sort_keys=True, separators=(",", ":")))
    stdout.write("\n")


def require_args(command: str, args: Iterable[str], count: int) -> list[str]:
    values = list(args)
    if len(values) != count:
        plural = "" if count == 1 else "s"
        raise UsageError(f"{command} requires {count} argument{plural}")
    return values


def command_version(stdout: TextIO) -> int:
    emit_json({"name": NAME, "version": VERSION}, stdout)
    return EXIT_SUCCESS


def command_set(args: list[str], stdout: TextIO) -> int:
    del stdout
    key, value = require_args("set", args, 2)
    path = store_path()
    store = load_store(path)
    store[key] = value
    save_store(path, store)
    return EXIT_SUCCESS


def command_get(args: list[str], stdout: TextIO) -> int:
    (key,) = require_args("get", args, 1)
    store = load_store(store_path())
    if key not in store:
        raise NotFoundError(f"key not found: {key}")
    stdout.write(store[key])
    stdout.write("\n")
    return EXIT_SUCCESS


def command_del(args: list[str], stdout: TextIO) -> int:
    del stdout
    (key,) = require_args("del", args, 1)
    path = store_path()
    store = load_store(path)
    if key not in store:
        raise NotFoundError(f"key not found: {key}")
    del store[key]
    save_store(path, store)
    return EXIT_SUCCESS


def command_list(args: list[str], stdout: TextIO) -> int:
    require_args("list", args, 0)
    emit_json(load_store(store_path()), stdout)
    return EXIT_SUCCESS


def command_clear(args: list[str], stdin: TextIO, stderr: TextIO) -> int:
    require_args("clear", args, 0)
    stderr.write("clear all pairs? [y/N]")
    stderr.flush()
    if stdin.readline().strip() == "y":
        save_store(store_path(), {})
    return EXIT_SUCCESS


def run(argv: list[str], stdin: TextIO, stdout: TextIO, stderr: TextIO) -> int:
    if not argv:
        raise UsageError("missing command")

    command = argv[0]
    args = argv[1:]

    if command == "version":
        require_args("version", args, 0)
        return command_version(stdout)
    if command == "set":
        return command_set(args, stdout)
    if command == "get":
        return command_get(args, stdout)
    if command == "del":
        return command_del(args, stdout)
    if command == "list":
        return command_list(args, stdout)
    if command == "clear":
        return command_clear(args, stdin, stderr)

    raise UsageError(f"unknown command: {command}")


def main(argv: list[str] | None = None) -> int:
    if argv is None:
        argv = sys.argv[1:]
    try:
        return run(argv, sys.stdin, sys.stdout, sys.stderr)
    except PykvError as exc:
        print(str(exc), file=sys.stderr)
        return exc.exit_code


if __name__ == "__main__":
    raise SystemExit(main())
