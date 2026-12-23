"""Validate the platform and both outputs, not just the build exit code."""
import hashlib
from pathlib import Path
import struct
import sys

platform, version = sys.argv[1:]
os_name, arch = platform.split("-", 1)
base = Path("build") / platform.replace("-", "_")
formats = (".exe", ".dll") if os_name == "windows" else ("", ".so")
for suffix in formats:
    path = base / ("elementum" + suffix)
    data = path.read_bytes()
    if os_name == "darwin":
        magic, cpu = struct.unpack_from("<II", data)
        assert magic == 0xFEEDFACF and cpu == {"x64": 0x1000007, "arm64": 0x100000C}[arch]
    elif os_name == "windows":
        offset, = struct.unpack_from("<I", data, 60)
        signature, cpu = struct.unpack_from("<4sH", data, offset)
        assert signature == b"PE\0\0" and cpu == {"x64": 0x8664, "x86": 0x14C}[arch]
    else:
        cpu, = struct.unpack_from("<H", data, 18)
        assert data[:4] == b"\x7fELF" and cpu == {"x64": 62, "x86": 3, "arm64": 183}.get(arch, 40)
        if os_name == "android":
            assert (base / "libc++_shared.so").is_file()
    assert version.encode() in data, f"unexpected version in {path}"
    # The upstream Makefile appends the digest of the ELF/PE/Mach-O payload.
    assert data[-41:] == hashlib.sha1(data[:-41]).hexdigest().encode() + b"\n", path
    print(path, len(data), hashlib.sha256(data).hexdigest())
