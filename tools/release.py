#!/usr/bin/env python3
"""Advance, check, and package one Circle and Circle Bridge release."""
import argparse
import json
import os
from pathlib import Path
import plistlib
import re
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
RECORD = ROOT / "internal/bridge/release.json"
INFO = ROOT / "Mac/Info.plist"
EXTENSION = ROOT / "Extension"
MANIFEST = EXTENSION / "manifest.json"


def version_key(value):
    if isinstance(value, str) and re.fullmatch(r"(?:0|[1-9][0-9]{0,4})(?:\.(?:0|[1-9][0-9]{0,4})){2}", value):
        numbers = tuple(map(int, value.split(".")))
        if 0 < max(numbers) <= 65535:
            return numbers
    raise ValueError(f"Invalid three-part release version {value!r}")


def metadata():
    record = json.loads(RECORD.read_bytes())
    version = record["version"]
    build = record["build"]
    if type(build) is not int or build < 1:
        raise ValueError("Expected a positive integer Mac build number")
    versions = [version_key(v) for v in [version] + record["previousBridges"]]
    if versions != sorted(set(versions), reverse=True):
        raise ValueError("Bridge release history must be unique and newest first")
    info = plistlib.loads(INFO.read_bytes())
    manifest = json.loads(MANIFEST.read_bytes())
    if (info["CFBundleShortVersionString"], info["CFBundleVersion"]) != (version, str(build)):
        raise ValueError(f"Mac/Info.plist must match Circle {version} build {build}")
    if manifest["version"] != version or manifest.get("version_name", version) != version:
        raise ValueError(f"Extension/manifest.json must match Circle {version}")
    return record, info, manifest


def replace_file(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as out:
        tmp = Path(out.name)
        try:
            out.write(data)
            out.close()
            tmp.chmod(path.stat().st_mode & 0o777)
            os.replace(tmp, path)
        finally:
            tmp.unlink(missing_ok=True)


def encode(value):
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode()


def bump(new):
    record, info, manifest = metadata()
    old = record["version"]
    if version_key(new) <= version_key(old):
        raise ValueError(f"The new version must be greater than {old}")
    record["previousBridges"].insert(0, old)
    record["version"] = manifest["version"] = info["CFBundleShortVersionString"] = new
    if "version_name" in manifest:
        manifest["version_name"] = new
    record["build"] += 1
    info["CFBundleVersion"] = str(record["build"])
    updates = {INFO: plistlib.dumps(info, sort_keys=False), MANIFEST: encode(manifest), RECORD: encode(record)}
    original = {p: p.read_bytes() for p in updates}
    changed = []
    try:
        for path, data in updates.items():
            replace_file(path, data)
            changed.append(path)
        metadata()
    except BaseException:
        for path in reversed(changed):
            replace_file(path, original[path])
        raise


def check_helpers(folder):
    stamp = RECORD.read_bytes()
    for name in ("circle", "relay"):
        if stamp not in (folder / name).read_bytes():
            raise ValueError(f"Rebuild {folder / name} for the current release")


def extension_files(folder):
    files = {}
    for file in sorted(folder.iterdir()):
        if (file.is_symlink() or not file.is_file() or file.name.startswith(".") or
                file.suffix not in {".js", ".json", ".html", ".css", ".png"}):
            raise ValueError(f"Unexpected extension entry {file}")
        files[file.name] = file.read_bytes()
    return files


def check_app(app, info, files):
    contents = app / "Contents"
    bundled = plistlib.loads((contents / "Info.plist").read_bytes())
    for key in ("CFBundleShortVersionString", "CFBundleVersion"):
        if bundled[key] != info[key]:
            raise ValueError(f"Bundle {key} does not match {INFO}")
    if extension_files(contents / "Resources/Extension") != files:
        raise ValueError("The app contains a different copy of Circle Bridge")
    check_helpers(contents / "Helpers")


def check_archive(path, prefix, files):
    if path.name != prefix + ".zip":
        raise ValueError(f"Expected {prefix}.zip")
    with zipfile.ZipFile(path) as archive:
        if sorted(archive.namelist()) != sorted(f"{prefix}/{name}" for name in files):
            raise ValueError("Unexpected extension archive contents")
        for name, data in files.items():
            if archive.read(f"{prefix}/{name}") != data:
                raise ValueError(f"Different {name} in the standalone extension")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("bump").add_argument("new_version")
    commands.add_parser("version")
    commands.add_parser("extension").add_argument("output", type=Path)
    check = commands.add_parser("check")
    check.add_argument("--app", type=Path)
    check.add_argument("--archive", type=Path)
    check.add_argument("--prebuilt", action="store_true")
    args = parser.parse_args()
    if args.command == "bump":
        bump(args.new_version)
    record, info, _ = metadata()
    version = record["version"]
    if args.command == "version":
        print(version)
        return
    files = extension_files(EXTENSION)
    prefix = f"Circle-Bridge-{version}"
    if args.command == "extension":
        args.output.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=args.output) as tmp:
            archive = Path(tmp) / (prefix + ".zip")
            with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as out:
                for name, data in files.items():
                    out.writestr(f"{prefix}/{name}", data)
            check_archive(archive, prefix, files)
            print(archive.replace(args.output / archive.name))
    elif args.command == "check":
        if args.prebuilt:
            check_helpers(ROOT / "prebuilt")
        if args.app:
            check_app(args.app, info, files)
        if args.archive:
            check_archive(args.archive, prefix, files)
    print(f"Circle and Circle Bridge {version} (Mac build {record['build']})")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, TypeError, plistlib.InvalidFileException, zipfile.BadZipFile) as e:
        sys.exit(f"Release check failed: {e}")
